package parity

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/packet"
)

func TestPacketStrategiesBudgetingAndFilters(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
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
		events = append(events, R{
			"seq": i + 5, "ts": "2026-11-27T08:00:00Z", "role": role, "kind": kind, "text": text,
			"refs": []string{"scripts/check.ts"},
			"turn": R{"turnId": "T-last", "turnType": "main", "workItemRefs": []string{"WI-1"}, "outcome": "retry-needed"},
		})
	}
	events = append(events, clone(events[len(events)-1]))
	events[len(events)-1]["seq"] = 50
	seed(t, s, "packet", "project-a", events, sampleCheckpoints())
	paths := s.SessionPaths("packet")
	writeJSON(t, paths.ContinuityJSON, R{
		"sessionId": "packet", "summary": "  Continue database migration  ",
		"touchedFiles": []any{" a.ts ", "a.ts", 17, nil}, "nextActions": []string{"verify tests", "review"},
	})
	canvas := filepath.Join(s.StateRoot, "offload", "canvas", "packet", "task-canvas.mmd")
	put(t, canvas, "graph TD\n A-->B\n")

	for _, strategy := range []string{"smart", "tail"} {
		for _, limit := range []int{0, 1, 3, 8, 30} {
			for _, tokenStrategy := range []string{"legacy", "balanced", "aggressive"} {
				t.Run(strategy+fmt.Sprint(limit)+tokenStrategy, func(t *testing.T) {
					input := R{
						"sessionId": "packet", "recallStrategy": strategy,
						"eventLimit": limit, "tokenStrategy": tokenStrategy, "tokenBudget": 150,
					}
					got, err := packet.Build(context.Background(), s, input)
					if err != nil {
						t.Fatal(err)
					}
					for _, section := range []string{
						"# ContextDB Report", "## Session Summary", "## Continuity",
						"## Latest Checkpoint", "## Related Checkpoints", "## Event Log", "## Offload References",
					} {
						if !strings.Contains(got.Markdown, section) {
							t.Fatalf("missing section %q", section)
						}
					}
					if !strings.Contains(got.Markdown, "tokenBudget=150") || !strings.Contains(got.Markdown, "strategy="+tokenStrategy) {
						t.Fatalf("missing budget metadata in header: %s", got.Markdown[:min(len(got.Markdown), 500)])
					}
					if !strings.Contains(got.Markdown, "Continue database migration") || strings.Count(got.Markdown, "- a.ts") != 1 {
						t.Fatalf("continuity normalization/dedupe failed")
					}
					if !strings.Contains(got.Markdown, "A-->B") {
						t.Fatalf("offload canvas missing from packet")
					}
					if strategy == "tail" && !strings.Contains(got.Markdown, "## Related Checkpoints\n1. (none)") {
						t.Fatalf("tail strategy should not query related checkpoints")
					}
					if strategy == "smart" && !strings.Contains(got.Markdown, "packet#C1") {
						t.Fatalf("smart strategy should surface related checkpoint packet#C1")
					}
				})
			}
		}
	}

	// Filter, dedupe, fallback strategy, and outputPath contracts.
	t.Run("filters-and-output-file", func(t *testing.T) {
		unbounded, err := packet.Build(context.Background(), s, R{"sessionId": "packet"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(unbounded.Markdown, "tokenBudget=unbounded") {
			t.Fatalf("default build should be unbounded")
		}

		noDedupe, err := packet.Build(context.Background(), s, R{"sessionId": "packet", "eventLimit": 0, "dedupeEvents": false})
		if err != nil {
			t.Fatal(err)
		}
		withDedupe, err := packet.Build(context.Background(), s, R{"sessionId": "packet", "eventLimit": 0, "dedupeEvents": true})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(noDedupe.Markdown, "filtered=50") || !strings.Contains(withDedupe.Markdown, "filtered=37") {
			t.Fatalf("dedupeEvents should collapse duplicate events (50 -> 37)")
		}

		filtered, err := packet.Build(context.Background(), s, R{"sessionId": "packet", "kinds": []string{"request"}, "refs": []string{"scripts/check.ts"}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(filtered.Markdown, "kinds=request refs=scripts/check.ts") {
			t.Fatalf("event filter header missing: %s", filtered.Markdown[:min(len(filtered.Markdown), 500)])
		}

		empty, err := packet.Build(context.Background(), s, R{"sessionId": "packet", "kinds": []string{"absent"}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(empty.Markdown, "selected=0 filtered=0") {
			t.Fatalf("absent kind filter should select 0 events")
		}

		fallbackStrategy, err := packet.Build(context.Background(), s, R{"sessionId": "packet", "tokenBudget": 100, "tokenStrategy": "unknown"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(fallbackStrategy.Markdown, "strategy=balanced") {
			t.Fatalf("unknown tokenStrategy should default to balanced")
		}

		written, err := packet.Build(context.Background(), s, R{"sessionId": "packet", "recallStrategy": "tail", "eventLimit": 3, "outputPath": "out/report.md"})
		if err != nil {
			t.Fatal(err)
		}
		if written.OutputPath != filepath.Join(s.WorkspaceRoot, "out", "report.md") {
			t.Fatalf("unexpected output path: %q", written.OutputPath)
		}
		raw, err := os.ReadFile(written.OutputPath)
		if err != nil || string(raw) != written.Markdown {
			t.Fatalf("output file mismatch: %v", err)
		}
	})

	// Large finite budgets succeed across all strategies.
	for _, budget := range []float64{2147483648, 1e15} {
		for _, strategy := range []string{"legacy", "balanced", "aggressive"} {
			got, err := packet.Build(context.Background(), s, R{"sessionId": "packet", "recallStrategy": "tail", "eventLimit": 0, "tokenBudget": budget, "tokenStrategy": strategy})
			if err != nil {
				t.Fatalf("large budget %g/%s failed: %v", budget, strategy, err)
			}
			if !strings.Contains(got.Markdown, "dropped=0 truncated=0") {
				t.Fatalf("large budget %g/%s should not drop or truncate events", budget, strategy)
			}
		}
	}

	// Telemetry hygiene in latest checkpoint block.
	cp := sampleCheckpoints()[0]
	cp["telemetry"] = R{
		"verification":    R{"result": " PASSED ", "evidence": " ignored "},
		"retryCount":      -1.2,
		"elapsedMs":       "12",
		"failureCategory": " TEST ",
		"cost":            R{"inputTokens": -2, "outputTokens": 3.9, "totalTokens": -1, "usd": -3},
	}
	put(t, paths.Checkpoints, lines([]R{cp}))
	got, err := packet.Build(context.Background(), s, R{"sessionId": "packet", "recallStrategy": "tail", "eventLimit": 1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Markdown, "Failure Category: test") || !strings.Contains(got.Markdown, "Cost: outputTokens=3 totalTokens=3") || strings.Contains(got.Markdown, "Retry Count:") || strings.Contains(got.Markdown, "usd=") {
		t.Fatalf("checkpoint telemetry normalization failed: %s", got.Markdown)
	}
}

func TestPacketLegacyRowsAndCanvasClipping(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	events := []R{
		{"ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "result", "text": R{"legacy": "object"}, "refs": []any{"b", 17, " a ", "b"}},
		{"seq": 2, "ts": "2026-11-27T08:00:00Z", "role": "assistant", "kind": "result", "text": nil, "refs": []string{}},
		{"seq": 3, "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "result", "text": strings.Repeat("x", 31) + "😀" + strings.Repeat("y", 350), "refs": []string{}},
	}
	seed(t, s, "legacy", "project-a", nil, nil)
	paths := s.SessionPaths("legacy")
	put(t, paths.Events, lines(events[:1])+"{malformed\n"+lines(events[1:]))
	put(t, filepath.Join(s.StateRoot, "offload", "canvas", "legacy", "task-canvas.mmd"), strings.Repeat("a", 11999)+"😀 canvas")

	for _, strategy := range []string{"legacy", "balanced", "aggressive"} {
		got, err := packet.Build(context.Background(), s, R{"sessionId": "legacy", "eventLimit": 0, "tokenBudget": 1, "tokenStrategy": strategy, "recallStrategy": "tail"})
		if err != nil {
			t.Fatalf("legacy build (%s): %v", strategy, err)
		}
		if !strings.Contains(got.Markdown, "filtered=3") {
			t.Fatalf("expected 3 valid legacy rows (malformed skipped), got: %s", got.Markdown[:min(len(got.Markdown), 500)])
		}
		if strings.Contains(got.Markdown, "😀 canvas") {
			t.Fatalf("oversized canvas should be clipped before tail")
		}
	}

	got, err := packet.Build(context.Background(), s, R{"sessionId": "legacy", "eventLimit": 0})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Markdown, "filtered=3") || !strings.Contains(got.Markdown, "tokenBudget=unbounded") {
		t.Fatalf("unbounded legacy build mismatch")
	}
}

func TestPacketCompressionBranches(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	seed(t, s, "compress", "project-a", nil, nil)
	for _, body := range []string{
		strings.Repeat("alpha beta\nbeta alpha\n", 50),
		strings.Repeat("at alpha\nat beta\n", 20),
		strings.Repeat("padding content ", 80),
	} {
		for _, strategy := range []string{"balanced", "aggressive"} {
			events := []R{{"seq": 1, "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "result", "text": body, "refs": []string{}}}
			put(t, s.SessionPaths("compress").Events, lines(events))
			got, err := packet.Build(context.Background(), s, R{"sessionId": "compress", "recallStrategy": "tail", "tokenBudget": 80, "tokenStrategy": strategy})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got.Markdown, "tokenBudget=80") || !strings.Contains(got.Markdown, "strategy="+strategy) {
				t.Fatalf("missing budget/strategy header for %s", strategy)
			}
			if strategy == "aggressive" && !strings.Contains(got.Markdown, "compressed=1 dropped=0 truncated=0") {
				t.Fatalf("safe compression branch not exercised: %s", got.Markdown[:min(len(got.Markdown), 500)])
			}
		}
	}
}
