package parity

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/packet"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// The oracle protocol and comparison use text16 JSON throughout. JS parses the
// actual JSON and compares its original code units, never Go-decoded surrogates.
func TestIncomingJSONUnitsGenealogy(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	seed(t, o, s, "units", "project-a", nil, nil)
	lone := text16.FromUnits([]uint16{'a', 0xD800, 'b', 0xDC00, 'c'})
	ref := "docs/" + text16.FromUnits([]uint16{0xD800}) + ".md"
	paths := s.SessionPaths("units")
	goal := strings.Repeat("x", 47) + "😀" + strings.Repeat("x", 210) + "😀 tail " + lone
	writeJSON(t, paths.Meta, R{"sessionId": "units", "agent": "agent", "project": "project-a", "goal": goal, "tags": []string{lone}, "status": "blocked", "createdAt": "2026-11-27T08:00:00.000Z", "updatedAt": "2026-11-27T08:00:00.000Z"})
	put(t, paths.Events, lines([]R{{"seq": 1, "ts": "2026-11-27T08:00:00Z", "role": "user", "kind": "request", "text": lone, "refs": []string{ref}, "turn": R{"turnId": lone}}}))
	put(t, paths.Checkpoints, lines([]R{{"seq": 1, "ts": "2026-11-27T08:00:00Z", "status": "blocked", "summary": lone, "nextActions": []string{lone}, "artifacts": []string{ref}}}))
	writeJSON(t, paths.ContinuityJSON, R{"summary": lone, "touchedFiles": []string{ref}})
	writeJSON(t, filepath.Join(paths.Dir, "handoff.json"), R{"progress": lone, "nextActions": []string{ref}})
	input := R{"includeEvents": true}
	got, err := query.Genealogy(context.Background(), s, input)
	if err != nil {
		t.Fatal(err)
	}
	o.compare(s, "genealogy", input, got)
}

func TestIncomingJSONUnitsPacketAndRecall(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	seed(t, o, s, "units", "project-a", nil, nil)
	lone := text16.FromUnits([]uint16{0xD800, 'x', 0xDC00})
	paths := s.SessionPaths("units")
	put(t, paths.Events, lines([]R{{"seq": 1, "ts": "2026-11-27T08:00:00Z", "role": "user", "kind": "request", "text": lone, "refs": []string{lone}, "turn": R{"turnId": lone}}}))
	put(t, paths.Checkpoints, lines([]R{{"seq": 1, "ts": "2026-11-27T08:00:00Z", "status": "blocked", "summary": lone + strings.Repeat("x", 176) + "😀 tail", "nextActions": []string{lone}, "artifacts": []string{lone}}}))
	writeJSON(t, paths.ContinuityJSON, R{"sessionId": "units", "summary": lone, "intent": lone, "touchedFiles": []string{lone}})
	t.Run("recall", func(t *testing.T) {
		input := R{}
		got, err := query.RecallSessions(context.Background(), s, input)
		if err != nil {
			t.Fatal(err)
		}
		o.compare(s, "recallSessions", input, got, t)
	})
	t.Run("packet", func(t *testing.T) {
		input := R{"sessionId": "units", "recallStrategy": "tail", "outputPath": "out/units.md"}
		got, err := packet.Build(context.Background(), s, input)
		if err != nil {
			t.Fatal(err)
		}
		o.compare(s, "buildContextPacket", input, got, t)
	})
	t.Run("lookup-fallback", func(t *testing.T) {
		input := R{"eventId": "units#0001"}
		got, err := query.GetEvent(context.Background(), s, input)
		if err != nil {
			t.Fatal(err)
		}
		o.compare(s, "getEventById", input, got, t)
	})
}

func TestMalformedRawUTF8PublicReads(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	seed(t, o, s, "raw", "project-a", nil, nil)
	bad := string([]byte{'a', 0xED, 0xA0, 0x80, 'b', 0xE2, 0x82})
	paths := s.SessionPaths("raw")
	put(t, paths.Summary, "# Summary\n"+bad)
	put(t, filepath.Join(s.StateRoot, "offload", "canvas", "raw", "task-canvas.mmd"), "graph TD\n"+bad)
	put(t, filepath.Join(s.Root, "sessions", "workspace-memory--default", "pinned.md"), bad)
	input := R{"sessionId": "raw", "recallStrategy": "tail"}
	built, err := packet.Build(context.Background(), s, input)
	if err != nil {
		t.Fatal(err)
	}
	o.compare(s, "buildContextPacket", input, built)
	put(t, paths.Events, `{"seq":1,"ts":"2026-11-27T08:00:00Z","role":"tool","kind":"raw","text":"`+bad+`","refs":[]}`+"\n")
	recalled, err := query.RecallSessions(context.Background(), s, R{})
	if err != nil {
		t.Fatal(err)
	}
	o.compare(s, "recallSessions", R{}, recalled)
	meta := `{"sessionId":"raw","agent":"` + bad + `","project":"project-a","goal":"raw bytes","status":"running","createdAt":"2026-11-27T08:00:00.000Z","updatedAt":"2026-11-27T08:00:00.000Z"}`
	put(t, paths.Meta, meta)
	graph, err := query.Genealogy(context.Background(), s, R{"includeEvents": true})
	if err != nil {
		t.Fatal(err)
	}
	o.compare(s, "genealogy", R{"includeEvents": true}, graph)
}
