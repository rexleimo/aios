package lifecycle

import (
	"context"
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type sourcePorts struct {
	calls, closed int
	verdict       string
	trace         []string
}

func (p *sourcePorts) Execute(context.Context, TurnInput) (Turn, error) {
	p.calls++
	return Turn{Fields: map[string]any{"outcome": "success", "summary": "fixture", "selfReport": map[string]any{"progressMade": true}}}, nil
}
func (p *sourcePorts) Close() error { p.closed++; return nil }
func (p *sourcePorts) Claim(context.Context, string) (func() error, error) {
	return func() error { return nil }, nil
}
func (p *sourcePorts) Readiness(context.Context, TurnInput) ([]string, error)          { return nil, nil }
func (p *sourcePorts) Prepare(context.Context, TurnInput) error                        { return nil }
func (p *sourcePorts) Complete(context.Context, TurnInput, scheduling.Iteration) error { return nil }
func (p *sourcePorts) Offload(context.Context, TurnInput, Turn, scheduling.Iteration) error {
	return nil
}
func (p *sourcePorts) Hook(context.Context, string, TurnInput, *scheduling.Iteration) (string, error) {
	return p.verdict, nil
}
func (p *sourcePorts) Checkpoint(context.Context, map[string]any, scheduling.Iteration) (any, error) {
	return map[string]any{"persisted": true, "checkpointId": "synthetic#C1"}, nil
}
func (p *sourcePorts) Continuity(context.Context, string, scheduling.Iteration) error { return nil }
func TestSourceTimedOutHookStallsAbortWithoutInfrastructureBackoff(t *testing.T) {
	p := &sourcePorts{verdict: "timed-out"}
	store := journal.Store{SessionDir: t.TempDir(), Session: "synthetic", Now: func() time.Time { return time.UnixMilli(1700000000000) }}
	result, err := Run(context.Background(), Options{Session: "synthetic", MaxIterations: 4}, Dependencies{Store: store, Turns: p, Context: p, Host: p, Hooks: p})
	if err != nil {
		t.Fatal(err)
	}
	if p.calls != 1 || p.closed != 1 {
		t.Fatalf("stall abort missed: calls=%d close=%d", p.calls, p.closed)
	}
	record, err := store.Read("iteration-0001.json")
	if err != nil {
		t.Fatal(err)
	}
	if record["outcome"] != "failed" || record["summary"] != "Aborted after 3 consecutive hook stalls (bounded wait expired)." || result.Summary["lastFailureClass"] != "runtime-error" {
		t.Fatal(record, result)
	}
	if !strings.Contains(strings.Join(stringsFrom(record["evidence"]), "|"), "consecutiveHookStalls=3") {
		t.Fatal(record)
	}
}
func stringsFrom(v any) []string {
	out := []string{}
	for _, entry := range v.([]any) {
		out = append(out, entry.(string))
	}
	return out
}
func TestCheckpointLogUsesSourceProjection(t *testing.T) {
	p := &sourcePorts{}
	store := journal.Store{SessionDir: t.TempDir(), Session: "synthetic", Now: time.Now}
	i, err := scheduling.Normalize(map[string]any{"sessionId": "synthetic", "iteration": 1, "outcome": "noop"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	d := Dependencies{Store: store, Context: p, Clock: RealClock{}}
	_, err = d.persist(context.Background(), map[string]any{"sessionId": "synthetic", "objective": "fixture"}, i, Turn{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(store.Dir(), "iteration-0001.log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var log map[string]any
	if err = json.Unmarshal(raw, &log); err != nil {
		t.Fatal(err)
	}
	if log["kind"] != "checkpoint" || log["status"] != "persisted" || log["checkpointId"] != "synthetic#C1" || log["stage"] != i.Stage {
		t.Fatal(log)
	}
	if _, ok := log["result"]; ok {
		t.Fatal("invented nested checkpoint envelope", log)
	}
}
