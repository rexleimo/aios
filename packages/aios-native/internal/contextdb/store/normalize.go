package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
)

func whitespace(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }
func trim(s string) string   { return strings.TrimSpace(s) }
func object(v any) contextdb.Record {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return contextdb.Record{}
}
func array(v any) []any {
	switch v := v.(type) {
	case []any:
		return v
	case []string:
		out := make([]any, len(v))
		for i, s := range v {
			out[i] = s
		}
		return out
	}
	return nil
}
func stringValue(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case nil:
		return "null"
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return jsNumber(v)
	case derivedCostTotal:
		return v.String()
	case int:
		return strconv.Itoa(v)
	case json.Number:
		if n, err := v.Float64(); err == nil {
			return jsNumber(n)
		}
		return string(v)
	case []any:
		parts := []string{}
		for _, item := range v {
			if item == nil {
				parts = append(parts, "")
			} else {
				parts = append(parts, stringValue(item))
			}
		}
		return strings.Join(parts, ",")
	case []string:
		return strings.Join(v, ",")
	case map[string]any:
		return "[object Object]"
	}
	return "undefined"
}
func property(row contextdb.Record, key string) string {
	v, ok := row[key]
	if !ok {
		return "undefined"
	}
	return stringValue(v)
}
func text(v any) string { s, _ := v.(string); return trim(s) }
func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case bool:
		return v
	case float64:
		return v != 0 && !math.IsNaN(v)
	case int:
		return v != 0
	case json.Number:
		n, _ := v.Float64()
		return n != 0 && !math.IsNaN(n)
	}
	return true
}
func fallback(v, other any) any {
	if v == nil {
		return other
	}
	switch value := v.(type) {
	case []string:
		if value == nil {
			return other
		}
	case []any:
		if value == nil {
			return other
		}
	case map[string]any:
		if value == nil {
			return other
		}
	}
	return v
}

func formatFiniteNumber(n float64) string {
	if n == 0 {
		return "0"
	}
	if math.Trunc(n) == n && math.Abs(n) < 1e15 {
		return strconv.FormatInt(int64(n), 10)
	}
	return strconv.FormatFloat(n, 'g', -1, 64)
}

func jsNumber(n float64) string {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return strconv.FormatFloat(n, 'e', -1, 64)
	}
	return formatFiniteNumber(n)
}
func number(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, !math.IsNaN(v) && !math.IsInf(v, 0)
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		n, err := v.Float64()
		return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
	}
	return 0, false
}
func sequenceNumber(v any) float64 {
	if n, ok := number(v); ok {
		return n
	}
	switch v := v.(type) {
	case bool:
		if v {
			return 1
		}
	case nil:
		return 0
	case []any:
		return sequenceNumber(stringValue(v))
	case []string:
		return sequenceNumber(stringValue(v))
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0
		}
		if n, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(n) {
			return n
		}
	}
	return 0
}
func idNumber(n float64) string {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return formatFiniteNumber(n)
}
func rowSequence(row contextdb.Record, index int) float64 {
	n, ok := number(row["seq"])
	if ok && n > 0 {
		return math.Floor(n)
	}
	return float64(index + 1)
}
func stateSequence(v any) float64 {
	n, ok := number(v)
	if ok && math.Floor(n) > 0 {
		return math.Floor(n)
	}
	return 0
}
func utf16Less(a, b string) bool {
	x, y := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return len(x) < len(y)
}
func stringsList(v any, scalar, sorted bool) []string {
	items := array(v)
	if scalar {
		if s, ok := v.(string); ok {
			items = []any{s}
		}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, item := range items {
		if s, ok := item.(string); ok {
			s = trim(s)
			if s != "" && !seen[s] {
				out = append(out, s)
				seen[s] = true
			}
		}
	}
	if sorted {
		sort.Slice(out, func(i, j int) bool { return utf16Less(out[i], out[j]) })
	}
	return out
}
func inline(v any) string {
	if v == nil {
		return ""
	}
	s := stringValue(v)
	return strings.Join(strings.FieldsFunc(s, whitespace), " ")
}
func hashText(s string) string {
	hash := sha256.Sum256([]byte(s))
	return hex.EncodeToString(hash[:])[:16]
}

func normalizeTurn(v any) contextdb.Record {
	raw := object(v)
	out := contextdb.Record{}
	for _, key := range []string{"turnId", "parentTurnId", "environment"} {
		if s := text(raw[key]); s != "" {
			out[key] = s
		}
	}
	for key, allowed := range map[string][]string{"turnType": {"main", "side", "system-maintenance", "verification"}, "hindsightStatus": {"pending", "evaluated", "na", "failed"}, "outcome": {"success", "correction", "retry-needed", "ambiguous", "unknown"}} {
		s := lower(text(raw[key]))
		for _, value := range allowed {
			if s == value {
				out[key] = s
			}
		}
	}
	for _, key := range []string{"workItemRefs", "nextStateRefs"} {
		if refs := stringsList(raw[key], false, true); len(refs) > 0 {
			out[key] = refs
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

type signatureTurn struct {
	TurnID          string   `json:"turnId"`
	ParentTurnID    string   `json:"parentTurnId"`
	TurnType        string   `json:"turnType"`
	Environment     string   `json:"environment"`
	WorkItemRefs    []string `json:"workItemRefs"`
	NextStateRefs   []string `json:"nextStateRefs"`
	HindsightStatus string   `json:"hindsightStatus"`
	Outcome         string   `json:"outcome"`
}

func serializeTurn(v any) string {
	turn := normalizeTurn(v)
	if turn == nil {
		return ""
	}
	value := signatureTurn{text(turn["turnId"]), text(turn["parentTurnId"]), text(turn["turnType"]), text(turn["environment"]), stringsList(turn["workItemRefs"], false, true), stringsList(turn["nextStateRefs"], false, true), text(turn["hindsightStatus"]), text(turn["outcome"])}
	raw, _ := jsonBytes(value, false)
	return strings.TrimSuffix(string(raw), "\n")
}
func eventSignature(event contextdb.Record) string {
	return hashText(property(event, "role") + "|" + property(event, "kind") + "|" + inline(event["text"]) + "|" + strings.Join(stringsList(event["refs"], true, true), ",") + "|" + serializeTurn(event["turn"]))
}

func lower(s string) string {
	return strings.ToLower(s)
}

var epochISO = regexp.MustCompile(`(?i)^(\d{4})(?:-(\d{2})(?:-(\d{2}))?)?(?:[T ](\d{2}):(\d{2})(?::(\d{2})(?:\.(\d+))?)?(Z|[+-]\d{2}:?\d{2})?)?$`)

func epoch(v any) int64 {
	raw, _ := v.(string)
	if m := epochISO.FindStringSubmatch(trim(raw)); m != nil {
		integer := func(index, fallback int) int {
			if m[index] == "" {
				return fallback
			}
			n, _ := strconv.Atoi(m[index])
			return n
		}
		year, month, day := integer(1, 0), integer(2, 1), integer(3, 1)
		hour, minute, second := integer(4, 0), integer(5, 0), integer(6, 0)
		if month < 1 || month > 12 || day < 1 || day > 31 || hour > 24 || minute > 59 || second > 59 || m[4] != "" && (m[2] == "" || m[3] == "") {
			return 0
		}
		fraction := m[7]
		if len(fraction) > 3 {
			fraction = fraction[:3]
		}
		for len(fraction) < 3 {
			fraction += "0"
		}
		millis, _ := strconv.Atoi(fraction)
		if hour == 24 && (minute != 0 || second != 0 || millis != 0) {
			return 0
		}
		zone := time.UTC
		if m[4] != "" && m[8] == "" {
			zone = time.Local
		}
		if z := m[8]; z != "" && !strings.EqualFold(z, "Z") {
			digits := strings.ReplaceAll(z[1:], ":", "")
			h, _ := strconv.Atoi(digits[:2])
			m, _ := strconv.Atoi(digits[2:])
			if h > 23 || m > 59 {
				return 0
			}
			offset := (h*60 + m) * 60
			if z[0] == '-' {
				offset = -offset
			}
			zone = time.FixedZone("", offset)
		}
		return time.Date(year, time.Month(month), day, hour, minute, second, millis*int(time.Millisecond), zone).UnixMilli()
	}
	for _, layout := range []string{time.RFC1123, time.RFC1123Z, "2006-1-2", "2006/1/2", "1/2/2006"} {
		if ts, err := time.ParseInLocation(layout, trim(raw), time.Local); err == nil {
			return ts.UnixMilli()
		}
	}
	return 0
}
