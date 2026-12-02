package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

func (s Store) ListHTTP(w http.ResponseWriter, r *http.Request) {
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	rows := s.List()
	filtered := []map[string]any{}
	for _, row := range rows {
		parts := []string{}
		for _, key := range []string{"sessionId", "agent", "project", "goal", "status"} {
			parts = append(parts, row[key].(string))
		}
		if query == "" || strings.Contains(strings.ToLower(strings.Join(parts, " ")), query) {
			filtered = append(filtered, row)
		}
	}
	wire.JSON(w, 200, map[string]any{"sessions": filtered, "total": len(rows)}, true)
}

func sessionStatus(err error) int {
	var failure *Error
	if errors.As(err, &failure) {
		return failure.Status
	}
	return 500
}

func (s Store) ExportHTTP(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	bundle, err := s.Export(id)
	if err != nil {
		wire.JSON(w, sessionStatus(err), map[string]any{"error": "export-failed", "detail": err.Error()}, false)
		return
	}
	w.Header().Set("content-disposition", `attachment; filename="`+id+`.json"`)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(bundle); err != nil {
		wire.JSON(w, 500, map[string]any{"error": "export-failed", "detail": err.Error()}, false)
		return
	}
	raw := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	w.Header().Set("content-type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	_, _ = w.Write(raw)
}

func (s Store) TrashHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := wire.ReadObject(r, 0)
	if err != nil {
		w.Header().Set("content-type", "text/plain;charset=UTF-8")
		wire.JSON(w, 400, map[string]any{"error": "invalid-body"}, false)
		return
	}
	actionVal, hasAction := body["action"]
	actionStr, _ := actionVal.(string)
	if actionStr != "trash" {
		w.Header().Set("content-type", "text/plain;charset=UTF-8")
		result := map[string]any{"error": "unknown-action"}
		if hasAction && actionVal != nil {
			result["action"] = actionVal
		}
		wire.JSON(w, 422, result, false)
		return
	}
	if confirm, _ := body["confirm"].(bool); !confirm {
		w.Header().Set("content-type", "text/plain;charset=UTF-8")
		wire.JSON(w, 409, map[string]any{"error": "confirmation-required"}, false)
		return
	}
	target, err := s.Trash(r.PathValue("id"))
	if err != nil {
		wire.JSON(w, sessionStatus(err), map[string]any{"error": "trash-failed", "detail": err.Error()}, false)
		return
	}
	wire.JSON(w, 200, map[string]any{"ok": true, "trashedTo": target}, false)
}
