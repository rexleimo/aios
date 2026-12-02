package memory

import (
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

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
		if match == nil || !eventID.MatchString(strings.TrimSpace(match[2])) {
			continue
		}
		entries = append(entries, map[string]string{"at": strings.TrimSpace(match[1]), "id": strings.TrimSpace(match[2]), "text": strings.TrimSpace(match[3])})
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
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := float64(10)
	if r.URL.Query().Has("limit") {
		if value, err := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("limit")), 64); err == nil && !math.IsNaN(value) && !math.IsInf(value, 0) && value > 0 {
			limit = math.Min(value, 50)
		}
	}
	pinned := h.Capability.Execute(r.Context(), capability.Request{Args: []string{"memo", "pin", "show"}})
	search := capability.Result{}
	if query != "" {
		search = h.Capability.Execute(r.Context(), capability.Request{Args: []string{"memo", "search", query, "--limit", strconv.FormatFloat(limit, 'f', -1, 64), "--level", "full"}})
	}
	entries := parseEntries(search.Stdout)
	var failure any
	if query != "" && (search.Err != nil || search.ExitCode != 0) {
		failure = capability.Slice(strings.TrimSpace(search.Stderr), 300)
		if search.Err != nil {
			failure = capability.Slice(search.Err.Error(), 300)
		}
	}
	wire.JSON(w, 200, map[string]any{"pinned": strings.TrimSpace(pinned.Stdout), "query": query, "entries": entries, "results": strings.TrimSpace(search.Stdout), "truncated": query != "" && float64(len(entries)) >= limit, "error": failure}, true)
}

func (h Handler) post(w http.ResponseWriter, r *http.Request) {
	body, err := wire.ReadObject(r, 0)
	if err != nil {
		wire.JSON(w, 400, map[string]any{"error": "invalid-body"}, true)
		return
	}
	if confirm, _ := body["confirm"].(bool); !confirm {
		wire.JSON(w, 409, map[string]any{"error": "confirmation-required", "detail": "写记忆需要显式确认"}, true)
		return
	}
	action, _ := body["action"].(string)
	id, _ := body["id"].(string)
	rawText, _ := body["text"].(string)
	text := strings.TrimSpace(rawText)
	args := []string{}
	valid := eventID.MatchString(strings.TrimSpace(id))
	switch action {
	case "memo.useful":
		args = []string{"memo", "useful", id}
	case "memo.supersede":
		n := utf8.RuneCountInString(text)
		valid = valid && n >= 8 && n <= 2000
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
		failure = capability.Slice(strings.TrimSpace(result.Stderr), 400)
		if result.Err != nil {
			failure = capability.Slice(result.Err.Error(), 400)
		}
	}
	wire.JSON(w, status, map[string]any{"ok": ok, "action": action, "id": id, "output": capability.Slice(strings.TrimSpace(result.Stdout), 800), "error": failure}, true)
}
