// Package http owns debug-hub HTTP API routing, SSE streaming, and Web UI serving.
package http

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type PublicStore interface {
	WriteLog(d.Value) (d.Value, error)
	ListTraces(d.Value) (d.Value, error)
	GetTrace(d.Value) (d.Value, error)
	SearchLogs(d.Value) (d.Value, error)
	GetStats() (d.Value, error)
	GetHealth() (d.Value, error)
	ClearLogs(d.Value) (d.Value, error)
}

type PublicEvents interface {
	Emit(d.Value)
	Serve(context.Context, http.ResponseWriter)
}

type Handler struct {
	Store  PublicStore
	Events PublicEvents
	Asset  func() ([]byte, error)
}

func writeJSON(w http.ResponseWriter, status int, v d.Value) {
	b, err := j.Stringify(v, 0)
	if err != nil {
		status = http.StatusInternalServerError
		b, _ = j.Stringify(d.Error(err.Error()), 0)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "" {
		path = "/"
	}
	method := r.Method

	if method == http.MethodGet && path == "/api/events" {
		h.Events.Serve(r.Context(), w)
		return
	}

	if method == http.MethodGet && (path == "/" || path == "/index.html") {
		b, err := h.Asset()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, d.Error(err.Error()))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
		return
	}

	status, result, err := h.dispatch(method, path, r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, d.Error(err.Error()))
		return
	}
	writeJSON(w, status, result)
}

func (h Handler) dispatch(method, path string, r *http.Request) (int, d.Value, error) {
	s := h.Store
	switch {
	case method == http.MethodPost && (path == "/api/logs/single" || path == "/api/logs"):
		return h.handleIngest(path, r.Body)
	case method == http.MethodGet && path == "/api/traces":
		v, err := s.ListTraces(d.U)
		return http.StatusOK, v, err
	case method == http.MethodGet && strings.HasPrefix(path, "/api/traces/") && len(path) > len("/api/traces/") && !strings.Contains(path[len("/api/traces/"):], "/"):
		id := path[len("/api/traces/"):]
		v, err := s.GetTrace(d.S(id))
		if err != nil {
			return http.StatusInternalServerError, d.U, err
		}
		if !v.Truthy() {
			return http.StatusNotFound, d.Error("Trace not found"), nil
		}
		return http.StatusOK, v, nil
	case method == http.MethodGet && path == "/api/logs/search":
		v, err := s.SearchLogs(parseSearchQuery(r))
		return http.StatusOK, v, err
	case method == http.MethodGet && path == "/api/stats":
		v, err := s.GetStats()
		return http.StatusOK, v, err
	case method == http.MethodGet && path == "/api/health":
		v, err := s.GetHealth()
		return http.StatusOK, v, err
	case method == http.MethodDelete && path == "/api/logs":
		_, err := s.ClearLogs(d.U)
		return http.StatusOK, d.O(d.F("success", d.B(true))), err
	default:
		return http.StatusNotFound, d.Error("Not found"), nil
	}
}

func (h Handler) handleIngest(path string, bodyReader io.Reader) (int, d.Value, error) {
	raw, err := io.ReadAll(bodyReader)
	if err != nil {
		return http.StatusInternalServerError, d.U, err
	}
	body, err := j.Parse(raw)
	if err != nil {
		return http.StatusBadRequest, d.Error("Invalid JSON body"), nil
	}
	if path == "/api/logs/single" {
		if !d.ValidLog(body) {
			return http.StatusBadRequest, d.Error("Invalid log entry: missing or invalid id/timestamp/level/message"), nil
		}
		if _, err := h.Store.WriteLog(body); err != nil {
			return http.StatusInternalServerError, d.U, err
		}
		h.Events.Emit(body)
		return http.StatusOK, d.O(d.F("success", d.B(true))), nil
	}
	if body.Kind != j.Array {
		return http.StatusBadRequest, d.Error("Invalid request: expected an array of log entries"), nil
	}
	written := 0
	for _, entry := range body.Items {
		if !d.ValidLog(entry) {
			continue
		}
		if _, err := h.Store.WriteLog(entry); err != nil {
			return http.StatusInternalServerError, d.U, err
		}
		h.Events.Emit(entry)
		written++
	}
	return http.StatusOK, d.O(
		d.F("success", d.B(true)),
		d.F("count", d.N(float64(written))),
		d.F("skipped", d.N(float64(len(body.Items)-written))),
	), nil
}

func parseSearchQuery(r *http.Request) d.Value {
	params := r.URL.Query()
	q := d.O()
	if kw := params.Get("keyword"); kw != "" {
		q.Set("keyword", d.S(kw))
	}
	if lvl := params.Get("level"); lvl != "" {
		q.Set("level", d.Level(d.S(lvl)))
	}
	if mod := params.Get("module"); mod != "" {
		q.Set("module", d.S(mod))
	}
	if tid := params.Get("traceId"); tid != "" {
		q.Set("traceId", d.S(tid))
	}
	for _, k := range []string{"since", "limit"} {
		if raw := params.Get(k); raw != "" {
			if n, err := strconv.ParseFloat(raw, 64); err == nil {
				q.Set(k, d.N(n))
			}
		}
	}
	return q
}
