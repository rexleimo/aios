package workspace

import (
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func ReadLegacyEvents(s *store.Store, id string) ([]any, error) {
	raw, err := files.ReadText(EventsPath(s, id))
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, line := range strings.Split(raw, "\n") {
		line = text16.TrimSpace(line)
		if line == "" {
			continue
		}
		value, err := text16.DecodeOrdered([]byte(line))
		if err == nil {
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
	query = text16.RootLower(text16.TrimSpace(query))
	out := []any{}
	for _, event := range events {
		row := store.Fields(event)
		if row["kind"] != "memo" {
			continue
		}
		if text16.JSTruthy(row["role"]) && text16.JSString(row["role"]) != "user" {
			continue
		}
		if query != "" && !strings.Contains(text16.RootLower(orText(row["text"])), query) {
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
	if !text16.JSTruthy(value) {
		return ""
	}
	return text16.JSString(value)
}
func property(fields map[string]any, key string) any {
	if value, ok := fields[key]; ok {
		return value
	}
	return text16.Undefined{}
}
func coalesce(value, fallback any) any {
	if text16.Nullish(value) {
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
	Event     *text16.Object `json:"event"`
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
	if text16.TrimSpace(raw) != "" {
		decoded, err = text16.DecodeOrdered([]byte(raw))
		valid = err == nil
	}
	state := store.Fields(decoded)
	seq := text16.JSNumber(property(state, "lastEventSeq"))
	if math.IsNaN(seq) || math.IsInf(seq, 0) || seq < 0 {
		seq = 0
		rows, err := ReadLegacyEvents(s, session.SessionID)
		if err != nil {
			return Mirrored{}, err
		}
		for _, raw := range rows {
			n := text16.JSNumber(property(store.Fields(raw), "seq"))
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
	event := text16.Ordered(text16.Field{Key: "ts", Value: ts}, text16.Field{Key: "seq", Value: seq}, text16.Field{Key: "role", Value: "user"}, text16.Field{Key: "kind", Value: "memo"}, text16.Field{Key: "text", Value: text}, text16.Field{Key: "refs", Value: references}, text16.Field{Key: "turn", Value: Turn(turnID)})
	data, err := text16.Stringify(event)
	if err != nil {
		return Mirrored{}, err
	}
	if err = files.AppendText(EventsPath(s, session.SessionID), string(data)+"\n"); err != nil {
		return Mirrored{}, err
	}
	if valid && decoded == nil {
		return Mirrored{}, &text16.ValueError{Name: "TypeError", Message: "Cannot read properties of null (reading 'lastCheckpointAt')"}
	}
	status := property(state, "status")
	if !text16.JSTruthy(status) {
		status = "running"
	}
	next, ok := state["nextActions"].([]any)
	if !ok {
		next = []any{}
	}
	if err = writeJSON(stateFile, text16.Ordered(text16.Field{Key: "sessionId", Value: session.SessionID}, text16.Field{Key: "lastEventAt", Value: ts}, text16.Field{Key: "lastEventSeq", Value: seq}, text16.Field{Key: "lastCheckpointAt", Value: coalesce(property(state, "lastCheckpointAt"), nil)}, text16.Field{Key: "lastCheckpointSeq", Value: coalesce(property(state, "lastCheckpointSeq"), 0)}, text16.Field{Key: "status", Value: status}, text16.Field{Key: "nextActions", Value: next})); err != nil {
		return Mirrored{}, err
	}
	return Mirrored{session.SessionID, seq, session.SessionID + "#" + text16.JSString(seq), event}, nil
}
func MirrorPinned(s *store.Store, space string, content any) error {
	session, err := Ensure(s, space, CLI)
	if err != nil {
		return err
	}
	return WritePinned(s, session.SessionID, content)
}
