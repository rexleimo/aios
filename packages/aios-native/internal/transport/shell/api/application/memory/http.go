package memory

import (
	"math"
	"net/http"
	"regexp"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

var eventID = regexp.MustCompile(`^memo:[a-z0-9-]+:[0-9]{17}-[0-9a-f]{8}$`)
var memoLine = regexp.MustCompile(`^-\s*\[([^\]]+)\]\s*\(([^)]+)\):\s*(.*)$`)

type Handler struct{ Capability capability.Port }

func parseEntries(output string) []map[string]string {
	entries := []map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		match := memoLine.FindStringSubmatch(line)
		if match == nil || !eventID.MatchString(j.Trim(match[2])) {
			continue
		}
		entries = append(entries, map[string]string{"at": j.Trim(match[1]), "id": j.Trim(match[2]), "text": j.Trim(match[3])})
	}
	return entries
}
func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		h.post(w, r)
		return
	}
	if err := h.Capability.Check(); err != nil {
		wire.JSON(w, 423, map[string]any{"error": "capability-process-absent"}, false)
		return
	}
	query := j.Trim(r.URL.Query().Get("q"))
	limit := float64(10)
	if r.URL.Query().Has("limit") {
		value := text16.ParseNumber(r.URL.Query().Get("limit"))
		if !math.IsNaN(value) && !math.IsInf(value, 0) && value > 0 {
			limit = math.Min(value, 50)
		}
	}
	pinned := h.Capability.Execute(r.Context(), capability.Request{Args: []string{"memo", "pin", "show"}})
	search := capability.Result{}
	if query != "" {
		search = h.Capability.Execute(r.Context(), capability.Request{Args: []string{"memo", "search", query, "--limit", j.Num(limit).JSString(), "--level", "full"}})
	}
	entries := parseEntries(search.Stdout)
	var failure any
	if query != "" && (search.Err != nil || search.ExitCode != 0) {
		failure = capability.Slice(j.Trim(search.Stderr), 300)
		if search.Err != nil {
			failure = capability.Slice(search.Err.Error(), 300)
		}
	}
	wire.JSON(w, 200, map[string]any{"pinned": j.Trim(pinned.Stdout), "query": query, "entries": entries, "results": j.Trim(search.Stdout), "truncated": query != "" && float64(len(entries)) >= limit, "error": failure}, true)
}
func (h Handler) post(w http.ResponseWriter, r *http.Request) {
	body, err := wire.ReadObject(r, 0)
	if err != nil {
		wire.JSON(w, 400, map[string]any{"error": "invalid-body"}, true)
		return
	}
	if !body.Get("confirm").Bool {
		wire.JSON(w, 409, map[string]any{"error": "confirmation-required", "detail": "写记忆需要显式确认"}, true)
		return
	}
	action, id, text := body.Get("action").Text, body.Get("id").Text, j.Trim(body.Get("text").Text)
	args := []string{}
	valid := eventID.MatchString(j.Trim(id))
	switch action {
	case "memo.useful":
		args = []string{"memo", "useful", id}
	case "memo.supersede":
		valid = valid && len(text16.Units(text)) >= 8 && len(text16.Units(text)) <= 2000
		args = []string{"memo", "add", text, "--supersedes", id}
	default:
		valid = false
	}
	if !valid {
		wire.JSON(w, 422, map[string]any{"error": "invalid-action", "action": action, "id": id}, true)
		return
	}
	result := h.Capability.Execute(r.Context(), capability.Request{Args: args})
	ok := result.Err == nil && result.ExitCode == 0
	var failure any
	status := 200
	if !ok {
		status = 500
		failure = capability.Slice(j.Trim(result.Stderr), 400)
		if result.Err != nil {
			failure = capability.Slice(result.Err.Error(), 400)
		}
	}
	wire.JSON(w, status, map[string]any{"ok": ok, "action": action, "id": id, "output": capability.Slice(j.Trim(result.Stdout), 800), "error": failure}, true)
}
