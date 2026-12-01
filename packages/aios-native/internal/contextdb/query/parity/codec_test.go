package parity

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/packet"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
)

func TestUnicodeClippingGenealogy(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	seed(t, s, "units", "project-a", nil, nil)
	paths := s.SessionPaths("units")
	goal := strings.Repeat("x", 47) + "😀" + strings.Repeat("x", 210) + "😀 tail 中文"
	writeJSON(t, paths.Meta, R{
		"sessionId": "units", "agent": "agent", "project": "project-a",
		"goal": goal, "tags": []string{"unicode", "中文"}, "status": "blocked",
		"createdAt": "2026-11-27T08:00:00.000Z", "updatedAt": "2026-11-27T08:00:00.000Z",
	})
	put(t, paths.Events, lines([]R{
		{"seq": 1, "ts": "2026-11-27T08:00:00Z", "role": "user", "kind": "request", "text": "unicode 😀 检索", "refs": []string{"docs/中文.md"}, "turn": R{"turnId": "T-😀"}},
	}))
	put(t, paths.Checkpoints, lines([]R{
		{"seq": 1, "ts": "2026-11-27T08:00:00Z", "status": "blocked", "summary": "blocked 😀 summary", "nextActions": []string{"retry 中文"}, "artifacts": []string{"docs/中文.md"}},
	}))
	writeJSON(t, paths.ContinuityJSON, R{"summary": "continuity 😀", "touchedFiles": []string{"docs/中文.md"}})
	writeJSON(t, filepath.Join(paths.Dir, "handoff.json"), R{"progress": "handoff 😀", "nextActions": []string{"docs/中文.md"}})

	got, err := query.Genealogy(context.Background(), s, R{"includeEvents": true})
	if err != nil {
		t.Fatal(err)
	}
	nodes := recordsOf(t, got["nodes"])
	var sessionNode R
	for _, n := range nodes {
		if stringOf(n, "id") == "session:units" {
			sessionNode = n
			break
		}
	}
	if sessionNode == nil {
		t.Fatalf("missing session:units node in %+v", nodes)
	}
	if !strings.HasSuffix(stringOf(sessionNode, "label"), "…") {
		t.Fatalf("expected clipped session label with ellipsis, got %q", stringOf(sessionNode, "label"))
	}
	if !strings.HasSuffix(stringOf(sessionNode, "summary"), "…") {
		t.Fatalf("expected clipped session summary with ellipsis, got %q", stringOf(sessionNode, "summary"))
	}
	if stringOf(sessionNode, "risk") != "blocked" {
		t.Fatalf("expected blocked risk, got %q", stringOf(sessionNode, "risk"))
	}
}

func TestUnicodePacketAndRecall(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	seed(t, s, "units", "project-a", nil, nil)
	paths := s.SessionPaths("units")
	put(t, paths.Events, lines([]R{
		{"seq": 1, "ts": "2026-11-27T08:00:00Z", "role": "user", "kind": "request", "text": "event 😀 中文", "refs": []string{"docs/中文.md"}, "turn": R{"turnId": "T-1"}},
	}))
	put(t, paths.Checkpoints, lines([]R{
		{"seq": 1, "ts": "2026-11-27T08:00:00Z", "status": "blocked", "summary": "prefix " + strings.Repeat("x", 176) + "😀 tail", "nextActions": []string{"next 😀"}, "artifacts": []string{"docs/中文.md"}},
	}))
	writeJSON(t, paths.ContinuityJSON, R{"sessionId": "units", "summary": "continuity 😀", "intent": "intent 中文", "touchedFiles": []string{"docs/中文.md"}})

	t.Run("recall", func(t *testing.T) {
		got, err := query.RecallSessions(context.Background(), s, R{})
		if err != nil {
			t.Fatal(err)
		}
		rows := recordsOf(t, got["results"])
		if len(rows) != 1 || stringOf(rows[0], "status") != "blocked" {
			t.Fatalf("unexpected recall rows: %+v", rows)
		}
		if !strings.HasSuffix(stringOf(rows[0], "summary"), "…") {
			t.Fatalf("expected clipped recall summary, got %q", stringOf(rows[0], "summary"))
		}
	})

	t.Run("packet", func(t *testing.T) {
		got, err := packet.Build(context.Background(), s, R{"sessionId": "units", "recallStrategy": "tail", "outputPath": "out/units.md"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got.Markdown, "continuity 😀") || !strings.Contains(got.Markdown, "event 😀 中文") {
			t.Fatalf("packet missing Unicode content: %s", got.Markdown)
		}
		raw, err := os.ReadFile(got.OutputPath)
		if err != nil || string(raw) != got.Markdown {
			t.Fatalf("packet output file mismatch: err=%v", err)
		}
	})

	t.Run("lookup-fallback", func(t *testing.T) {
		got, err := query.GetEvent(context.Background(), s, R{"eventId": "units#0001"})
		if err != nil {
			t.Fatal(err)
		}
		ev := got["event"].(R)
		if stringOf(ev, "text") != "event 😀 中文" {
			t.Fatalf("unexpected fallback event text: %+v", ev)
		}
	})
}

func TestMalformedRawUTF8PublicReads(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	seed(t, s, "raw", "project-a", nil, nil)
	bad := string([]byte{'a', 0xED, 0xA0, 0x80, 'b', 0xE2, 0x82})
	paths := s.SessionPaths("raw")
	put(t, paths.Summary, "# Summary\n"+bad)
	put(t, filepath.Join(s.StateRoot, "offload", "canvas", "raw", "task-canvas.mmd"), "graph TD\n"+bad)
	put(t, filepath.Join(s.Root, "sessions", "workspace-memory--default", "pinned.md"), bad)

	built, err := packet.Build(context.Background(), s, R{"sessionId": "raw", "recallStrategy": "tail"})
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(built.Markdown) || !strings.Contains(built.Markdown, "\ufffd") {
		t.Fatalf("packet should sanitize malformed UTF-8 with U+FFFD: %q", built.Markdown)
	}

	put(t, paths.Events, `{"seq":1,"ts":"2026-11-27T08:00:00Z","role":"tool","kind":"raw","text":"`+bad+`","refs":[]}`+"\n")
	recalled, err := query.RecallSessions(context.Background(), s, R{})
	if err != nil {
		t.Fatal(err)
	}
	rows := recordsOf(t, recalled["results"])
	if len(rows) != 1 || !utf8.ValidString(stringOf(rows[0], "summary")) || !strings.Contains(stringOf(rows[0], "summary"), "\ufffd") {
		t.Fatalf("recall should sanitize malformed UTF-8: %+v", rows)
	}

	meta := `{"sessionId":"raw","agent":"` + bad + `","project":"project-a","goal":"raw bytes","status":"running","createdAt":"2026-11-27T08:00:00.000Z","updatedAt":"2026-11-27T08:00:00.000Z"}`
	put(t, paths.Meta, meta)
	graph, err := query.Genealogy(context.Background(), s, R{"includeEvents": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range recordsOf(t, graph["nodes"]) {
		if !utf8.ValidString(stringOf(node, "label")) || !utf8.ValidString(stringOf(node, "summary")) {
			t.Fatalf("genealogy node contains invalid UTF-8: %+v", node)
		}
	}
}
