package actions

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

type spec struct {
	args            []string
	confirm, client bool
}

var specs = map[string]spec{
	"status.refresh":       {args: []string{"status", "--json"}},
	"skill.health":         {args: []string{"skill", "health", "--json"}},
	"doctor.run":           {args: []string{"doctor"}},
	"client.setup.preview": {args: []string{"setup", "--dry-run", "--client"}, client: true},
	"client.setup.apply":   {args: []string{"setup", "--client"}, confirm: true, client: true},
}

type Handler struct {
	Root           string
	Capability     capability.Port
	ClearSnapshots func()
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	spec, exists := specs[id]
	if !exists {
		wire.JSON(w, 404, map[string]any{"error": "unknown-action", "id": id}, false)
		return
	}
	body, _ := wire.ReadObject(r, 0)
	confirm, _ := body["confirm"].(bool)
	if spec.confirm && !confirm {
		wire.JSON(w, 409, map[string]any{"error": "confirmation-required", "id": id, "detail": "this action writes outside the repository; send {\"confirm\": true}"}, false)
		return
	}
	args := append([]string{}, spec.args...)
	if spec.client {
		client, ok := body["client"].(string)
		raw, _ := os.ReadFile(filepath.Join(h.Root, "config/host-capabilities.json"))
		var document struct {
			Clients map[string]any `json:"clients"`
		}
		_ = json.Unmarshal(raw, &document)
		_, declared := document.Clients[client]
		if !ok || !declared {
			wire.JSON(w, 400, map[string]any{"error": "unknown-client", "id": id, "detail": "the client id must be one declared in config/host-capabilities.json"}, false)
			return
		}
		args = append(args, client)
		if spec.confirm {
			args = append(args, "--yes")
		}
	}
	if err := h.Capability.Check(); err != nil || h.Capability.Stream == nil {
		wire.JSON(w, 423, map[string]any{"error": "capability-process-absent", "detail": h.Capability.Identity}, false)
		return
	}
	w.Header().Set("content-type", "text/event-stream; charset=utf-8")
	w.Header().Set("cache-control", "no-store")
	w.Header().Set("connection", "keep-alive")
	w.WriteHeader(200)
	argv := append([]string{"scripts/aios.mjs"}, args...)
	_ = wire.Frame(w, "start", map[string]any{"id": id, "argv": argv})
	var lock sync.Mutex
	result := h.Capability.Stream(r.Context(), capability.Request{Args: args}, func(channel, chunk string) {
		lock.Lock()
		defer lock.Unlock()
		_ = wire.Frame(w, channel, map[string]any{"chunk": chunk})
	})
	if result.Err != nil {
		_ = wire.Frame(w, "error", map[string]any{"message": result.Err.Error()})
		return
	}
	if id == "status.refresh" && h.ClearSnapshots != nil {
		h.ClearSnapshots()
	}
	_ = wire.Frame(w, "result", map[string]any{"exitCode": result.ExitCode, "ok": result.ExitCode == 0 || id == "status.refresh" && result.ExitCode == 1})
}
