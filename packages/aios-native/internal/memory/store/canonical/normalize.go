package canonical

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/extraction"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func str(v any) string {
	if text16.Nullish(v) {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return strconv.FormatFloat(x, 'f', -1, 64)
		}
		return text16.FiniteNumberString(x)
	case json.Number:
		return text16.JSString(x)
	case *text16.Object, text16.BigInt, text16.JSMap, text16.JSSet:
		return text16.JSString(v)
	case []string:
		return strings.Join(x, ",")
	case []any:
		parts := make([]string, len(x))
		for i, v := range x {
			parts[i] = str(v)
		}
		return strings.Join(parts, ",")
	case map[string]any, Event:
		return "[object Object]"
	}
	return fmt.Sprint(v)
}
func truthy(v any) bool {
	return text16.JSTruthy(v)
}
func firstTruthy(values ...any) any {
	for _, v := range values {
		if truthy(v) {
			return v
		}
	}
	return nil
}
func object(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return x
	case Event:
		return map[string]any(x)
	case *text16.Object:
		out := map[string]any{}
		if x != nil {
			for _, field := range x.Fields {
				out[field.Key] = field.Value
			}
		}
		return out
	}
	return map[string]any{}
}
func list(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case []string:
		out := make([]any, len(x))
		for i, v := range x {
			out[i] = v
		}
		return out
	}
	return nil
}

// ECMAScript whitespace excludes U+0085 and includes the BOM U+FEFF.
func jsSpace(r rune) bool {
	return text16.IsSpace(r)
}
func trim(s string) string { return text16.TrimSpace(s) }
func text(v any) string    { return trim(str(v)) }
func defaultText(v any, fallback string) string {
	if !truthy(v) {
		return fallback
	}
	return str(v)
}
func contains(items []string, want string) bool {
	for _, v := range items {
		if v == want {
			return true
		}
	}
	return false
}
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, e := x.Float64()
		return f, e == nil
	}
	return 0, false
}

func NormalizeSpace(v string) string {
	if v = trim(v); v != "" {
		return v
	}
	return "default"
}
func NormalizeAgent(v string) string { return lower(trim(v)) }

func lower(s string) string { return text16.RootLower(s) }

var scopeSeparators = regexp.MustCompile(`[-\s\x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)

func NormalizeScope(v string) (string, error) {
	v = scopeSeparators.ReplaceAllString(lower(trim(v)), "_")
	switch v {
	case "", "project", "shared", "global", "project_shared":
		return "project_shared", nil
	case "private", "agent", "agent_private":
		return "agent_private", nil
	case "agent_ephemeral":
		return v, nil
	}
	return "", fmt.Errorf("memo scope must be one of: project_shared, agent_private, agent_ephemeral")
}
func NormalizeStorage(v string) (string, error) {
	switch lower(trim(v)) {
	case "stream", "file-stream", "file":
		return "file", nil
	case "split":
		return "split", nil
	}
	return "", fmt.Errorf("storage must be one of: split, file")
}
func SanitizeSpace(v string) string {
	original := NormalizeSpace(v)
	units := []uint16{}
	dash := false
	for _, unit := range text16.Units(lower(original)) {
		r := rune(unit)
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) || jsSpace(r) || r == '-' {
			if !dash {
				units = append(units, '-')
			}
			dash = true
		} else {
			units = append(units, unit)
			dash = false
		}
	}
	result := strings.Trim(text16.FromUnits(units), "-")
	if result != "" {
		return result
	}
	return "space-" + hashText(original)[:10]
}
func hashText(s string) string {
	h := sha256.Sum256([]byte(text16.UTF8(s)))
	return hex.EncodeToString(h[:])
}
func uniqueStrings(v any, refs bool) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, item := range list(v) {
		value := str(firstTruthy(item, ""))
		if refs {
			value = strings.TrimLeft(value, "#")
		}
		value = trim(value)
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}
func extractionEntities(v any) []string {
	return extraction.Entities(v)
}

func LengthUTF16(s string) int {
	return len(text16.Units(s))
}

// SliceUTF16 uses JavaScript's slice indexes, including negative indexes.
// Boundaries retain isolated units until an explicit JSON or UTF-8 boundary.
func SliceUTF16(s string, start, end int) string {
	return text16.Slice(s, start, end)
}

func normalizeRow(raw any, storage string) (Event, error) {
	if raw == nil {
		return nil, nil
	}
	row := object(raw)
	space := NormalizeSpace(str(firstTruthy(row["space"], row["spaceName"], "default")))
	provenance := storedProvenance(row["provenance"])
	scope, err := NormalizeScope(str(firstTruthy(row["scope"], row["memoryScope"], "project_shared")))
	if err != nil {
		return nil, err
	}
	version := any(1)
	if _, ok := number(row["schemaVersion"]); ok {
		version = row["schemaVersion"]
	}
	ts := defaultText(row["ts"], "")
	valid := NormalizeISO(row["validAt"])
	if valid == "" {
		valid = NormalizeISO(ts)
	}
	e := Event{"schemaVersion": version, "eventId": defaultText(row["eventId"], ""), "storage": defaultText(row["storage"], storage), "space": space, "spaceKey": firstTruthy(row["spaceKey"], SanitizeSpace(space)), "ts": ts,
		"role": defaultText(row["role"], "user"), "kind": defaultText(row["kind"], "memo"), "text": defaultText(row["text"], ""), "refs": uniqueStrings(row["refs"], true), "scope": scope, "agent": NormalizeAgent(str(firstTruthy(row["agent"], row["agentNamespace"]))), "claimStatus": claimStatus(row["claimStatus"], provenance), "provenance": provenance, "validAt": valid, "supersedes": uniqueStrings(row["supersedes"], false)}
	if _, ok := number(row["seq"]); ok {
		e["seq"] = row["seq"]
	}
	if entities := extractionEntities(row["entities"]); len(entities) > 0 {
		e["entities"] = entities
	}
	confidence := lower(text(row["confidence"]))
	if confidence == "high" || confidence == "medium" {
		e["confidence"] = confidence
	}
	evidence := row["evidenceRef"]
	if evidence == nil {
		evidence = row["evidence_ref"]
	}
	if v := text(evidence); v != "" && list(row["evidenceRef"]) == nil && list(row["evidence_ref"]) == nil {
		e["evidenceRef"] = v
	}
	if truthy(row["promotionOf"]) {
		e["promotionOf"] = text(row["promotionOf"])
	}
	if denials := normalizeDenials(row["supersedeDenied"]); len(denials) > 0 {
		e["supersedeDenied"] = denials
	}
	for _, key := range []string{"turn", "legacy"} {
		if row[key] != nil {
			switch row[key].(type) {
			case map[string]any, Event, []any, *text16.Object:
				e[key] = row[key]
			}
		}
	}
	if e["kind"] != "memo" || text(e["text"]) == "" {
		return nil, nil
	}
	return e, nil
}

var limitPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)

func NormalizeLimit(value any, fallback float64) float64 {
	raw := ""
	if !text16.Nullish(value) {
		raw = text16.JSString(value)
	}
	prefix := limitPrefix.FindString(strings.TrimLeftFunc(raw, jsSpace))
	parsed, err := strconv.ParseFloat(prefix, 64)
	if err != nil || math.IsInf(parsed, 0) || parsed <= 0 {
		return fallback
	}
	return parsed
}
func NormalizeEvents(rows []any, storage string) ([]Event, error) {
	out := []Event{}
	for _, row := range rows {
		event, err := normalizeRow(row, storage)
		if err != nil {
			return nil, err
		}
		if event != nil {
			out = append(out, event)
		}
	}
	return out, nil
}
func Fields(value any) map[string]any { return object(value) }
func Refs(value any) []string         { return uniqueStrings(value, true) }
func Supersedes(value any) []string   { return uniqueStrings(value, false) }

type LegacyInput struct {
	Raw              any
	SessionID, Space string
	Index            int
}

// NewLegacyEvent translates legacy input, then uses the shared governance owner.
func NewLegacyEvent(storage string, input LegacyInput) (Event, bool, error) {
	raw := object(input.Raw)
	if raw["kind"] != "memo" {
		return nil, false, nil
	}
	seq, ok := number(raw["seq"])
	if !ok {
		seq = float64(input.Index + 1)
	}
	id := firstTruthy(raw["eventId"], "legacy:"+input.SessionID+"#"+text16.FiniteNumberString(seq))
	e, err := constructEvent(storage, Event{"space": input.Space, "text": raw["text"], "refs": raw["refs"], "turn": raw["turn"], "ts": raw["ts"], "eventId": id, "legacy": Event{"sessionId": input.SessionID, "seq": seq}}, legacyEvent)
	return e, true, err
}

// SortEventsAscending is the canonical stored-event ordering used by source
// projections and migration writes. It copies the slice, retaining stable ties.
func SortEventsAscending(events []Event, icuDirectory string) ([]Event, error) {
	u, err := icu.NewWithDirectory(icuDirectory)
	if err != nil {
		return nil, err
	}
	defer u.Close()
	out := append([]Event{}, events...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if order := u.Compare(str(firstTruthy(a["ts"], "")), str(firstTruthy(b["ts"], ""))); order != 0 {
			return order < 0
		}
		difference := text16.JSNumber(firstTruthy(a["seq"], 0)) - text16.JSNumber(firstTruthy(b["seq"], 0))
		if difference != 0 {
			return difference < 0
		}
		return u.Compare(str(firstTruthy(a["eventId"], "")), str(firstTruthy(b["eventId"], ""))) < 0
	})
	return out, u.Err()
}
