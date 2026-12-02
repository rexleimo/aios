package workspace

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func isSpace(r rune) bool       { return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff' }
func trimSpace(s string) string { return strings.TrimFunc(s, isSpace) }
func rootLower(s string) string { return cases.Lower(language.Und).String(s) }

func jsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	default:
		return true
	}
}

func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		if x == 0 {
			return "0"
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}

func jsNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return math.NaN()
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		if s := trimSpace(x); s != "" {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				return f
			}
		}
	}
	return math.NaN()
}

func ReadLegacyEvents(s *store.Store, id string) ([]any, error) {
	raw, err := files.ReadText(EventsPath(s, id))
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, line := range strings.Split(raw, "\n") {
		line = trimSpace(line)
		if line == "" {
			continue
		}
		var value any
		if err := json.Unmarshal([]byte(line), &value); err == nil {
			out = append(out, value)
		}
	}
	return out, nil
}
func LegacyRows(s *store.Store, space, query string, limit float64) ([]any, error) {
	id := SessionID(space)
	if !files.Exists(EventsPath(s, id)) {
		return []any{}, nil
	}
	events, err := ReadLegacyEvents(s, id)
	if err != nil {
		return nil, err
	}
	query = rootLower(trimSpace(query))
	out := []any{}
	for _, event := range events {
		row := store.Fields(event)
		if row["kind"] != "memo" {
			continue
		}
		if jsTruthy(row["role"]) && jsString(row["role"]) != "user" {
			continue
		}
		if query != "" && !strings.Contains(rootLower(orText(row["text"])), query) {
			continue
		}
		out = append(out, event)
	}
	start := 0.0
	if !math.IsNaN(limit) {
		start = math.Trunc(-limit)
	}
	if start < 0 {
		start = math.Max(float64(len(out))+start, 0)
	} else {
		start = math.Min(start, float64(len(out)))
	}
	out = out[int(start):]
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}
func orText(value any) string {
	if !jsTruthy(value) {
		return ""
	}
	return jsString(value)
}
func coalesce(value, fallback any) any {
	if value == nil {
		return fallback
	}
	return value
}

type MirrorInput struct {
	Space, Text string
	Refs        any
	TurnID      string
	Record      any
}
type Mirrored struct {
	SessionID string         `json:"sessionId"`
	Seq       float64        `json:"seq"`
	EventID   string         `json:"eventId"`
	Event     map[string]any `json:"event"`
}

func MirrorEvent(s *store.Store, input MirrorInput) (Mirrored, error) {
	session, err := Ensure(s, input.Space, CLI)
	if err != nil {
		return Mirrored{}, err
	}
	stateFile := filepath.Join(session.Dir, "state.json")
	raw, err := files.ReadText(stateFile)
	if err != nil {
		return Mirrored{}, err
	}
	var decoded any
	valid := false
	if trimSpace(raw) != "" {
		err = json.Unmarshal([]byte(raw), &decoded)
		valid = err == nil
	}
	state := store.Fields(decoded)
	seq := jsNumber(state["lastEventSeq"])
	if math.IsNaN(seq) || math.IsInf(seq, 0) || seq < 0 {
		seq = 0
		rows, err := ReadLegacyEvents(s, session.SessionID)
		if err != nil {
			return Mirrored{}, err
		}
		for _, raw := range rows {
			n := jsNumber(store.Fields(raw)["seq"])
			if !math.IsNaN(n) && !math.IsInf(n, 0) && n > seq {
				seq = n
			}
		}
	}
	seq++
	record := store.Fields(input.Record)
	ts := orText(record["ts"])
	if ts == "" {
		ts = orText(record["timestamp"])
	}
	if ts == "" {
		ts = store.FormatISO(time.Now())
	}
	text := orText(record["text"])
	if text == "" {
		text = input.Text
	}
	references := record["refs"]
	switch references.(type) {
	case []any, []string:
	default:
		references = input.Refs
		if references == nil {
			references = []any{}
		}
	}
	turnID := input.TurnID
	if turnID == "" {
		turnID, err = CreateTurnID(input.Space)
		if err != nil {
			return Mirrored{}, err
		}
	}
	event := map[string]any{
		"ts":   ts,
		"seq":  seq,
		"role": "user",
		"kind": "memo",
		"text": text,
		"refs": references,
		"turn": Turn(turnID),
	}
	data, err := json.Marshal(event)
	if err != nil {
		return Mirrored{}, err
	}
	if err = files.AppendText(EventsPath(s, session.SessionID), string(data)+"\n"); err != nil {
		return Mirrored{}, err
	}
	if valid && decoded == nil {
		return Mirrored{}, fmt.Errorf("state.json cannot be null")
	}
	status := state["status"]
	if !jsTruthy(status) {
		status = "running"
	}
	next, ok := state["nextActions"].([]any)
	if !ok {
		next = []any{}
	}
	stateDoc := struct {
		SessionID         string  `json:"sessionId"`
		LastEventAt       string  `json:"lastEventAt"`
		LastEventSeq      float64 `json:"lastEventSeq"`
		LastCheckpointAt  any     `json:"lastCheckpointAt"`
		LastCheckpointSeq any     `json:"lastCheckpointSeq"`
		Status            any     `json:"status"`
		NextActions       []any   `json:"nextActions"`
	}{session.SessionID, ts, seq, coalesce(state["lastCheckpointAt"], nil), coalesce(state["lastCheckpointSeq"], 0), status, next}
	if err = writeJSON(stateFile, stateDoc); err != nil {
		return Mirrored{}, err
	}
	return Mirrored{session.SessionID, seq, session.SessionID + "#" + jsString(seq), event}, nil
}
func MirrorPinned(s *store.Store, space string, content any) error {
	session, err := Ensure(s, space, CLI)
	if err != nil {
		return err
	}
	return WritePinned(s, session.SessionID, content)
}
