package packet

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	handoffpkg "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/handoff"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func bullets(raw any, empty string) []string {
	out := []string{}
	for _, item := range value.List(raw) {
		out = append(out, "- "+value.String(item))
	}
	if len(out) == 0 {
		return []string{empty}
	}
	return out
}
func nonnegative(raw any, integer bool) (float64, bool) {
	n := value.Number(raw)
	if !value.Numeric(raw) || !value.Finite(n) {
		return 0, false
	}
	if integer {
		n = math.Floor(n)
	}
	if n < 0 {
		return 0, false
	}
	return n, true
}
func telemetry(raw any, l *value.Language) []string {
	r := value.Object(raw)
	lines := []string{}
	v := value.Object(r["verification"])
	result, evidence := "", ""
	if s, ok := v["result"].(string); ok {
		result = value.TrimString(s)
	}
	if s, ok := v["evidence"].(string); ok {
		evidence = value.TrimString(s)
	}
	if contains([]string{"unknown", "passed", "failed", "partial"}, result) {
		suffix := ""
		if evidence != "" {
			suffix = " (" + evidence + ")"
		}
		lines = append(lines, "- Verification: "+result+suffix)
	}
	if n, ok := nonnegative(r["retryCount"], true); ok {
		lines = append(lines, "- Retry Count: "+value.String(n))
	}
	if s, ok := r["failureCategory"].(string); ok {
		if s = l.Lower(value.TrimString(s)); s != "" {
			lines = append(lines, "- Failure Category: "+s)
		}
	}
	if n, ok := nonnegative(r["elapsedMs"], true); ok {
		lines = append(lines, "- Elapsed: "+value.String(n)+" ms")
	}
	cost := value.Object(r["cost"])
	in, hasIn := nonnegative(cost["inputTokens"], true)
	out, hasOut := nonnegative(cost["outputTokens"], true)
	total, hasTotal := nonnegative(cost["totalTokens"], true)
	if !hasTotal && (hasIn || hasOut) {
		total = in + out
		hasTotal = true
	}
	parts := []string{}
	if hasIn {
		parts = append(parts, "inputTokens="+value.String(in))
	}
	if hasOut {
		parts = append(parts, "outputTokens="+value.String(out))
	}
	if hasTotal {
		parts = append(parts, "totalTokens="+value.String(total))
	}
	if n, ok := nonnegative(cost["usd"], false); ok {
		parts = append(parts, "usd="+value.String(n))
	}
	if len(parts) > 0 {
		lines = append(lines, "- Cost: "+strings.Join(parts, " "))
	}
	if len(lines) == 0 {
		return []string{"- (none)"}
	}
	return lines
}
func checkpointBlock(cp R, l *value.Language) string {
	if cp == nil {
		return "No checkpoint yet."
	}
	seq := value.Field(cp, "seq")
	if value.Nullish(seq) {
		seq = "(legacy)"
	}
	lines := []string{"- Status: " + value.String(value.Field(cp, "status")), "- Time: " + value.String(value.Field(cp, "ts")), "- Sequence: " + value.String(seq), "", "Next Actions:"}
	lines = append(lines, bullets(cp["nextActions"], "- (none)")...)
	lines = append(lines, "", "Telemetry:")
	lines = append(lines, telemetry(cp["telemetry"], l)...)
	lines = append(lines, "", "Artifacts:")
	lines = append(lines, bullets(cp["artifacts"], "- (none)")...)
	return strings.Join(lines, "\n")
}
func continuityBlock(s *store.Store, file string) string {
	raw, err := store.ReadJSON(file)
	if err != nil {
		return "No continuity summary yet."
	}
	session, ok := raw["sessionId"].(string)
	if !ok || value.TrimString(session) == "" {
		return "No continuity summary yet."
	}
	summary, ok := raw["summary"].(string)
	if !ok || value.TrimString(summary) == "" {
		return "No continuity summary yet."
	}
	intent, _ := raw["intent"].(string)
	intent = value.TrimString(intent)
	if intent == "" {
		intent = "continue current session"
	}
	updated, _ := raw["updatedAt"].(string)
	updated = value.TrimString(updated)
	if updated == "" {
		updated = s.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}
	normalize := func(raw any) []string {
		out := []string{}
		for _, v := range value.List(raw) {
			if v := value.TrimString(value.String(v)); v != "" {
				out = append(out, v)
			}
		}
		return value.Unique(out)
	}
	lines := []string{"- Intent: " + intent, "- Updated: " + updated, "", value.TrimString(summary), "", "Touched Files:"}
	lines = append(lines, bullets(normalize(raw["touchedFiles"]), "- (none recorded)")...)
	lines = append(lines, "", "Next Actions:")
	lines = append(lines, bullets(normalize(raw["nextActions"]), "- (none recorded)")...)
	return strings.Join(lines, "\n")
}
func workspacePinnedEntries(s *store.Store) []string {
	candidates := []string{
		filepath.Join(s.StateRoot, "memo", "file", "pinned", "default.md"),
		filepath.Join(s.StateRoot, "memo", "split", "pinned", "default.md"),
		filepath.Join(s.Root, "sessions", "workspace-memory--default", "pinned.md"),
	}
	for _, file := range candidates {
		raw, err := os.ReadFile(file)
		if err != nil || strings.TrimSpace(string(raw)) == "" {
			continue
		}
		entries := []string{}
		for _, part := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n\n") {
			if part = strings.TrimSpace(part); part != "" {
				entries = append(entries, part)
			}
		}
		if len(entries) > 0 {
			return entries
		}
	}
	return nil
}
func handoffBlock(s *store.Store, dir, session string) string {
	raw, err := store.ReadJSON(filepath.Join(dir, "handoff.json"))
	if err != nil {
		return ""
	}
	if !handoffpkg.Injectable(handoffpkg.Packet(raw), session, s.WorkspaceRoot) {
		return ""
	}
	lines := []string{}
	if intent := value.TrimString(value.String(value.Coalesce(raw["intent"], ""))); intent != "" {
		lines = append(lines, "- Intent: "+intent)
	}
	if progress := value.TrimString(value.String(value.Coalesce(raw["progress"], ""))); progress != "" {
		lines = append(lines, "", progress)
	}
	if len(value.List(raw["nextActions"])) > 0 {
		lines = append(lines, "", "Next Actions:")
		lines = append(lines, bullets(raw["nextActions"], "")...)
	}
	if len(value.List(raw["blockers"])) > 0 {
		lines = append(lines, "", "Blockers:")
		lines = append(lines, bullets(raw["blockers"], "")...)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n")
}
func offloadBlock(s *store.Store, session string) (value.Text, error) {
	safe := value.Units(session)
	if len(safe) == 0 {
		safe = value.Units("default")
	}
	for i, u := range safe {
		if !(u >= 'a' && u <= 'z' || u >= 'A' && u <= 'Z' || u >= '0' && u <= '9' || u == '.' || u == '_' || u == '-') {
			safe[i] = '_'
		}
	}
	safe = safe.Slice(0, 128)
	selected := ""
	var newest int64
	for _, prefix := range []string{"offload/canvas", "offload/split/canvas"} {
		file := filepath.Join(s.StateRoot, filepath.FromSlash(prefix), safe.String(), "task-canvas.mmd")
		info, err := os.Stat(file)
		if err == nil && info.Mode().IsRegular() && (selected == "" || info.ModTime().UnixNano() > newest) {
			selected = file
			newest = info.ModTime().UnixNano()
		}
	}
	if selected == "" {
		return value.Units("1. (none)"), nil
	}
	raw, err := os.ReadFile(selected)
	if err != nil {
		return nil, err
	}
	text := value.Units(string(raw))
	truncated := len(text) > 12000
	if truncated {
		text = value.Concat(text.Slice(0, 12000).TrimEnd(), "\n%% [truncated: canvas exceeds 12000 chars]\n")
	}
	rel, _ := filepath.Rel(s.WorkspaceRoot, selected)
	lines := []value.Text{value.Units("- Path: " + filepath.ToSlash(rel)), value.Units("- Recall: inspect this graph first; use `aios refs grep/read` for only the node-level raw evidence you need.")}
	if truncated {
		lines = append(lines, value.Units("- Truncated: yes"))
	}
	lines = append(lines, value.Units(""), value.Units("```mermaid"), text.TrimEnd(), value.Units("```"))
	return value.Lines(lines), nil
}
func eventBlock(events []R, session string) value.Text {
	if len(events) == 0 {
		return value.Units("1. (no events yet)")
	}
	lines := []value.Text{}
	for i, event := range events {
		id := session + "#" + value.String(value.Or(event["seq"], "?"))
		refs := value.Refs(event["refs"])
		refsLabel := ""
		if len(refs) > 0 {
			refsLabel = " refs=[" + strings.Join(refs, ", ") + "]"
		}
		t := turn(event["turn"])
		bits := []string{}
		for _, pair := range [][2]string{{"turnId", "turn"}, {"turnType", "type"}, {"environment", "env"}} {
			if value.Truth(t[pair[0]]) {
				bits = append(bits, pair[1]+"="+value.String(t[pair[0]]))
			}
		}
		if len(value.List(t["workItemRefs"])) > 0 {
			bits = append(bits, "wi="+value.Join(t["workItemRefs"], ","))
		}
		turnLabel := ""
		if len(bits) > 0 {
			turnLabel = " turn=[" + strings.Join(bits, " ") + "]"
		}
		prefix := fmt.Sprintf("%d. [%s] (%s) %s/%s%s%s: ", i+1, value.String(value.Field(event, "ts")), id, value.String(value.Field(event, "role")), value.String(value.Field(event, "kind")), refsLabel, turnLabel)
		lines = append(lines, value.Concat(prefix, value.Inline(event["text"])))
	}
	return value.Lines(lines)
}
