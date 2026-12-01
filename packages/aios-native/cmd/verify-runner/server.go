package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const headerTimeout = 5 * time.Second

type host struct {
	directory string
	token     string
	mu        sync.Mutex
	runs      map[string]*run
	closing   bool
	server    *http.Server
	stopped   chan struct{}

	shutdownError error
}

func newHost(directory, token string) *host {
	return &host{directory: directory, token: token, runs: map[string]*run{}, stopped: make(chan struct{})}
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (h *host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+h.token)) != 1 {
		respond(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	if r.Header.Get("Origin") != "" {
		respond(w, http.StatusForbidden, map[string]string{"error": "browser origins are not allowed"})
		return
	}
	if r.URL.Path == "/start" && r.Method == http.MethodPost {
		h.start(w, r)
		return
	}
	if r.URL.Path == "/shutdown" && r.Method == http.MethodPost {
		h.mu.Lock()
		first := !h.closing
		h.closing = true
		h.mu.Unlock()
		respond(w, http.StatusOK, map[string]bool{"closing": true})
		if first {
			go h.shutdown()
		}
		return
	}
	h.mu.Lock()
	owned := h.runs[r.URL.Query().Get("id")]
	h.mu.Unlock()
	if owned == nil {
		respond(w, http.StatusNotFound, map[string]string{"error": "unknown run"})
		return
	}
	switch {
	case r.URL.Path == "/status" && r.Method == http.MethodGet:
		h.status(w, owned)
	case r.URL.Path == "/wait" && r.Method == http.MethodGet:
		select {
		case <-owned.done:
		case <-r.Context().Done():
			return
		case <-time.After(30 * time.Second):
		}
		h.status(w, owned)
	case r.URL.Path == "/close-input" && r.Method == http.MethodPost:
		owned.closeInput()
		respond(w, http.StatusOK, map[string]string{"id": owned.id})
	case r.URL.Path == "/cancel" && r.Method == http.MethodPost:
		owned.cancel()
		select {
		case <-owned.done:
			h.status(w, owned)
		case <-r.Context().Done():
		}
	default:
		respond(w, http.StatusMethodNotAllowed, map[string]string{"error": "unsupported operation"})
	}
}

func (h *host) status(w http.ResponseWriter, owned *run) {
	select {
	case <-owned.done:
		if owned.persistError != nil {
			respond(w, http.StatusInternalServerError, map[string]string{"error": owned.persistError.Error(), "id": owned.id})
		} else {
			respond(w, http.StatusOK, owned.result)
		}
	default:
		respond(w, http.StatusOK, map[string]any{"id": owned.id, "done": false})
	}
}

func (h *host) start(w http.ResponseWriter, r *http.Request) {
	var request specification
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		respond(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	active := 0
	for _, owned := range h.runs {
		select {
		case <-owned.done:
		default:
			active++
		}
	}
	if h.closing || active >= 4 {
		respond(w, http.StatusServiceUnavailable, map[string]string{"error": "host closing or concurrency limit reached"})
		return
	}
	owned, err := startRun(h.directory, request)
	if err != nil {
		respond(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	h.runs[owned.id] = owned
	respond(w, http.StatusAccepted, map[string]string{"id": owned.id})
}

func (h *host) shutdown() {
	defer close(h.stopped)
	h.mu.Lock()
	owned := make([]*run, 0, len(h.runs))
	for _, current := range h.runs {
		owned = append(owned, current)
	}
	h.mu.Unlock()
	for _, current := range owned {
		current.cancel()
		<-current.done
		if current.persistError != nil {
			h.shutdownError = errors.Join(h.shutdownError, fmt.Errorf("run %s evidence persistence: %w", current.id, current.persistError))
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.server.Shutdown(ctx); err != nil {
		h.shutdownError = errors.Join(h.shutdownError, fmt.Errorf("verification HTTP shutdown: %w", err))
		_ = h.server.Close()
	}
}
