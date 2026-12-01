package parity

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/packet"
)

func TestPacketDifferential(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	events := sampleEvents()
	for i := 0; i < 45; i++ {
		text := fmt.Sprintf("routine output %d", i)
		if i%13 == 0 {
			text = strings.Repeat("alpha beta\nbeta alpha\n", 50)
		}
		if i%17 == 0 {
			text = strings.Repeat("padding content ", 80)
		}
		role, kind := "tool", "result"
		if i%7 == 0 {
			text = "failed database error\n" + strings.Repeat("repeated line\n", 15)
			for j := 0; j < 15; j++ {
				text += fmt.Sprintf(" at module%d.run (file.ts:3)\n", j)
			}
			text += "next action: go test scripts/check.ts"
		}
		if i%11 == 0 {
			role = "user"
			kind = "request"
			text = "recall database fix TODO scripts/check.ts " + strings.Repeat("long content ", 80)
		}
		events = append(events, R{"seq": i + 5, "ts": "2026-11-27T08:00:00Z", "role": role, "kind": kind, "text": text, "refs": []string{"scripts/check.ts"}, "turn": R{"turnId": "T-last", "turnType": "main", "workItemRefs": []string{"WI-1"}, "outcome": "retry-needed"}})
	}
	events = append(events, clone(events[len(events)-1]))
	events[len(events)-1]["seq"] = 50
	seed(t, o, s, "packet", "project-a", events, sampleCheckpoints())
	paths := s.SessionPaths("packet")
	writeJSON(t, paths.ContinuityJSON, R{"sessionId": "packet", "summary": "  Continue database migration  ", "touchedFiles": []any{" a.ts ", "a.ts", 17, nil}, "nextActions": []string{"verify tests", "review"}})
	canvas := filepath.Join(s.StateRoot, "offload", "canvas", "packet", "task-canvas.mmd")
	put(t, canvas, "graph TD\n A-->B\n")
	for _, strategy := range []string{"smart", "tail"} {
		for _, limit := range []int{0, 1, 3, 8, 30} {
			for _, tokenStrategy := range []string{"legacy", "balanced", "aggressive"} {
				input := R{"sessionId": "packet", "recallStrategy": strategy, "eventLimit": limit, "tokenStrategy": tokenStrategy, "tokenBudget": 150}
				t.Run(strategy+fmt.Sprint(limit)+tokenStrategy, func(t *testing.T) {
					got, err := packet.Build(context.Background(), s, input)
					if err != nil {
						t.Fatal(err)
					}
					o.compare(s, "buildContextPacket", input, got)
				})
			}
		}
	}
	for _, input := range []R{{"sessionId": "packet"}, {"sessionId": "packet", "eventLimit": 3.5}, {"sessionId": "packet", "eventLimit": 1, "dedupeEvents": false}, {"sessionId": "packet", "kinds": []string{"request"}, "refs": []string{"scripts/check.ts"}}, {"sessionId": "packet", "kinds": []string{"absent"}}, {"sessionId": "packet", "tokenBudget": 0.5, "tokenStrategy": "unknown"}, {"sessionId": "packet", "recallStrategy": "tail", "eventLimit": 3, "outputPath": "out/report.md"}} {
		got, err := packet.Build(context.Background(), s, input)
		if err != nil {
			t.Fatal(err)
		}
		o.compare(s, "buildContextPacket", input, got)
		if got.OutputPath != "" {
			bytes, err := os.ReadFile(got.OutputPath)
			if err != nil || string(bytes) != got.Markdown {
				t.Fatalf("output file: %v", err)
			}
		}
	}
	for _, budget := range []float64{0.5, 2147483648, 9223372036854775808, 1e21, 1e30, math.MaxFloat64} {
		for _, strategy := range []string{"legacy", "balanced", "aggressive"} {
			t.Run(fmt.Sprintf("budget-%g-%s", budget, strategy), func(t *testing.T) {
				input := R{"sessionId": "packet", "recallStrategy": "tail", "eventLimit": 0, "tokenBudget": budget, "tokenStrategy": strategy}
				got, err := packet.Build(context.Background(), s, input)
				if err != nil {
					t.Fatal(err)
				}
				o.compare(s, "buildContextPacket", input, got)
			})
		}
	}
	cp := sampleCheckpoints()[0]
	cp["telemetry"] = R{"verification": R{"result": " PASSED ", "evidence": " ignored "}, "retryCount": -1.2, "elapsedMs": "12", "failureCategory": " TEST ", "cost": R{"inputTokens": -2, "outputTokens": 3.9, "totalTokens": -1, "usd": -3}}
	put(t, paths.Checkpoints, lines([]R{cp}))
	input := R{"sessionId": "packet", "recallStrategy": "tail", "eventLimit": 1}
	got, err := packet.Build(context.Background(), s, input)
	if err != nil {
		t.Fatal(err)
	}
	o.compare(s, "buildContextPacket", input, got)
}
func TestPacketLegacyAndUTF16(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	events := []R{{"ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "result", "text": R{"legacy": "object"}, "refs": []any{"b", 17, " a ", "b"}}, {"seq": 2, "ts": "2026-11-27T08:00:00Z", "role": "assistant", "kind": "result", "text": nil, "refs": []string{}}, {"seq": 3, "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "result", "text": strings.Repeat("x", 31) + "😀" + strings.Repeat("y", 350), "refs": []string{}}}
	// TS sidecar rebuild rejects object-valued text; packet rendering still
	// promises to tolerate legacy canonical rows. Keep that boundary explicit.
	seed(t, o, s, "legacy", "project-a", nil, nil)
	paths := s.SessionPaths("legacy")
	put(t, paths.Events, lines(events[:1])+"{malformed\n"+lines(events[1:]))
	put(t, filepath.Join(s.StateRoot, "offload", "canvas", "legacy", "task-canvas.mmd"), strings.Repeat("a", 11999)+"😀 canvas")
	for _, strategy := range []string{"legacy", "balanced", "aggressive"} {
		input := R{"sessionId": "legacy", "eventLimit": 0, "tokenBudget": 1, "tokenStrategy": strategy, "recallStrategy": "tail"}
		got, err := packet.Build(context.Background(), s, input)
		if err != nil {
			t.Fatal(err)
		}
		o.compare(s, "buildContextPacket", input, got)
	}
	input := R{"sessionId": "legacy", "eventLimit": 0}
	got, err := packet.Build(context.Background(), s, input)
	if err != nil {
		t.Fatal(err)
	}
	o.compare(s, "buildContextPacket", input, got)
}

func TestPacketCompressionBranches(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	seed(t, o, s, "compress", "project-a", nil, nil)
	for _, body := range []string{strings.Repeat("alpha beta\nbeta alpha\n", 50), strings.Repeat("at alpha\nat beta\n", 20), strings.Repeat("padding content ", 80)} {
		for _, strategy := range []string{"balanced", "aggressive"} {
			events := []R{{"seq": 1, "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "result", "text": body, "refs": []string{}}}
			put(t, s.SessionPaths("compress").Events, lines(events))
			input := R{"sessionId": "compress", "recallStrategy": "tail", "tokenBudget": 80, "tokenStrategy": strategy}
			got, err := packet.Build(context.Background(), s, input)
			if err != nil {
				t.Fatal(err)
			}
			o.compare(s, "buildContextPacket", input, got)
			if strategy == "aggressive" && !strings.Contains(got.Markdown, "compressed=1 dropped=0 truncated=0") {
				t.Fatal("safe compression branch not exercised")
			}
		}
	}
}
