package harness_test

import (
	"bytes"
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type loopClock struct{ now time.Time }

func (c *loopClock) Now() time.Time { return c.now }
func (c *loopClock) Sleep(ctx context.Context, d time.Duration) error {
	c.now = c.now.Add(d)
	return ctx.Err()
}

type loopEffects struct {
	trace *[]string
	fail  string
}

func (e loopEffects) Checkpoint(context.Context, map[string]any, scheduling.Iteration) (any, error) {
	*e.trace = append(*e.trace, "checkpoint")
	if e.fail == "checkpoint" {
		return nil, errors.New("checkpoint fault")
	}
	return map[string]any{"persisted": true}, nil
}
func (e loopEffects) Continuity(context.Context, string, scheduling.Iteration) error {
	*e.trace = append(*e.trace, "continuity")
	if e.fail == "continuity" {
		return errors.New("continuity fault")
	}
	return nil
}
func (e loopEffects) Claim(context.Context, string) (func() error, error) {
	*e.trace = append(*e.trace, "claim")
	return func() error { *e.trace = append(*e.trace, "release"); return nil }, nil
}
func (e loopEffects) Readiness(context.Context, lifecycle.TurnInput) ([]string, error) {
	return nil, nil
}
func (e loopEffects) Prepare(context.Context, lifecycle.TurnInput) error {
	*e.trace = append(*e.trace, "prepare")
	return nil
}
func (e loopEffects) Complete(context.Context, lifecycle.TurnInput, scheduling.Iteration) error {
	*e.trace = append(*e.trace, "plan-complete")
	return nil
}
func (e loopEffects) Offload(context.Context, lifecycle.TurnInput, lifecycle.Turn, scheduling.Iteration) error {
	*e.trace = append(*e.trace, "offload")
	return nil
}
func (e loopEffects) Hook(_ context.Context, name string, _ lifecycle.TurnInput, _ *scheduling.Iteration) (string, error) {
	*e.trace = append(*e.trace, name)
	return "ok", nil
}

type loopTurns struct {
	trace     *[]string
	count     int
	bypasses  []bool
	run       process.OwnedRun
	uncertain bool
	execute   func(context.Context, lifecycle.TurnInput) (lifecycle.Turn, error)
}

func (f *loopTurns) Execute(ctx context.Context, in lifecycle.TurnInput) (lifecycle.Turn, error) {
	f.count++
	f.bypasses = append(f.bypasses, in.Bypass)
	*f.trace = append(*f.trace, "execute")
	if f.execute != nil {
		return f.execute(ctx, in)
	}
	return lifecycle.Turn{Fields: map[string]any{"outcome": "success", "summary": "fixture", "shouldStop": true, "selfReport": map[string]any{"progressMade": true}}}, nil
}
func (f *loopTurns) Close() error {
	*f.trace = append(*f.trace, "close")
	if f.run != nil {
		p, _ := f.run.Cancel("loop end")
		if !p.OwnedTreeGone || !p.ReadersJoined || !p.InputJoined {
			return errors.New("owned cleanup unproved")
		}
	}
	if f.uncertain {
		return errors.New("synthetic unproved cleanup")
	}
	return nil
}
func loopDependencies(t *testing.T, turns *loopTurns, trace *[]string) (lifecycle.Dependencies, journal.Store) {
	clock := &loopClock{time.UnixMilli(1700000000000)}
	store := journal.Store{SessionDir: t.TempDir(), Session: "synthetic", Now: clock.Now, Before: func(op string) error { *trace = append(*trace, op); return nil }}
	effects := loopEffects{trace: trace}
	return lifecycle.Dependencies{Store: store, Turns: turns, Context: effects, Host: effects, Hooks: effects, Clock: clock}, store
}
func TestLoopOrdersCommitAndClose(t *testing.T) {
	trace := []string{}
	turns := &loopTurns{trace: &trace}
	deps, store := loopDependencies(t, turns, &trace)
	result, err := lifecycle.Run(context.Background(), lifecycle.Options{Session: "synthetic", Objective: "fixture", MaxIterations: 1}, deps)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary["lastOutcome"] != "success" {
		t.Fatal(result)
	}
	joined := strings.Join(trace, "|")
	for _, sequence := range []string{"onTurnStart|prepare|hook-events.jsonl|execute|close|onTurnComplete|onBeforeContinuityCommit|checkpoint|iteration-0001.json|iteration-0001.log.jsonl|continuity|run-summary.json", "onSessionEnd|release"} {
		if !strings.Contains(joined, sequence) {
			t.Fatal("source ordering", joined)
		}
	}
	record, err := store.Read("iteration-0001.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"material", "selfReport", "taskId"} {
		if _, ok := record[key]; ok {
			t.Fatal("legacy persisted field drift", key)
		}
	}
}
func TestLoopSafeBypassAndAbsoluteCeiling(t *testing.T) {
	for _, maxTurns := range []int{1, 3} {
		t.Run(string(rune('0'+maxTurns)), func(t *testing.T) {
			trace := []string{}
			turns := &loopTurns{trace: &trace}
			turns.execute = func(_ context.Context, in lifecycle.TurnInput) (lifecycle.Turn, error) {
				if in.Iteration == 1 {
					return lifecycle.Turn{Fields: map[string]any{"outcome": "human-gate", "summary": "operator gate"}}, nil
				}
				return lifecycle.Turn{Fields: map[string]any{"outcome": "success", "selfReport": map[string]any{"progressMade": true}, "summary": "claimed material"}}, nil
			}
			deps, _ := loopDependencies(t, turns, &trace)
			quota := scheduling.DefaultQuota()
			quota.Enabled = true
			cadence := scheduling.DefaultCadence()
			cadence.Enabled = true
			result, err := lifecycle.Run(context.Background(), lifecycle.Options{Session: "synthetic", MaxIterations: maxTurns, Pacing: &lifecycle.Pacing{Quota: quota, Cadence: cadence, SafeBypass: true}}, deps)
			if err != nil {
				t.Fatal(err)
			}
			if turns.count != min(maxTurns, 2) {
				t.Fatal("bypass ceiling", turns.count)
			}
			if result.Summary["lastOutcome"] != "human-gate" {
				t.Fatal("bypass material escaped", result)
			}
			if maxTurns > 1 && (!turns.bypasses[1] || turns.bypasses[0]) {
				t.Fatal(turns.bypasses)
			}
		})
	}
}
func TestLoopThrownTurnJoinsOwnedChildBeforeRelease(t *testing.T) {
	trace := []string{}
	turns := &loopTurns{trace: &trace}
	deps, _ := loopDependencies(t, turns, &trace)
	turns.execute = func(ctx context.Context, in lifecycle.TurnInput) (lifecycle.Turn, error) {
		run, err := process.StartOwned(ctx, fixtureSpec(t, "output"), nil, &bytes.Buffer{}, &bytes.Buffer{})
		if err != nil {
			return lifecycle.Turn{}, err
		}
		turns.run = run
		return lifecycle.Turn{}, errors.New("synthetic host exception")
	}
	_, err := lifecycle.Run(context.Background(), lifecycle.Options{Session: "synthetic", MaxIterations: 1}, deps)
	if err == nil {
		t.Fatal("exception swallowed")
	}
	if turns.run == nil {
		t.Fatal("owned process not exercised")
	}
	proof, _ := turns.run.Wait()
	clean(t, proof)
	if !strings.HasSuffix(strings.Join(trace, "|"), "close|release") {
		t.Fatal(trace)
	}
}
func TestLoopUncertainCleanupRetainsOwner(t *testing.T) {
	trace := []string{}
	turns := &loopTurns{trace: &trace, uncertain: true}
	deps, _ := loopDependencies(t, turns, &trace)
	_, err := lifecycle.Run(context.Background(), lifecycle.Options{Session: "synthetic"}, deps)
	if err == nil {
		t.Fatal("uncertainty accepted")
	}
	if strings.Contains(strings.Join(trace, "|"), "release") {
		t.Fatal("owner released before proven cleanup")
	}
}
func TestJournalCrashAndCorruptLatest(t *testing.T) {
	trace := []string{}
	turns := &loopTurns{trace: &trace}
	deps, store := loopDependencies(t, turns, &trace)
	deps.Context = loopEffects{trace: &trace, fail: "continuity"}
	_, err := lifecycle.Run(context.Background(), lifecycle.Options{Session: "synthetic"}, deps)
	if err == nil {
		t.Fatal("required continuity fault swallowed")
	}
	record, err := store.Latest()
	if err != nil || record == nil || record.Iteration != 1 {
		t.Fatal(record, err)
	}
	summary, _ := store.Summary()
	report, err := store.Consistency(summary)
	if err != nil || report["consistent"] != false {
		t.Fatal(report, err)
	}
	if err = os.WriteFile(filepath.Join(store.Dir(), "iteration-0002.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	record, err = store.Latest()
	if err != nil || record.Iteration != 2 || !record.Unreadable {
		t.Fatal(record, err)
	}
}

func TestTerminalCleanupBarrierBeforePublication(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		name := "joined"
		if uncertain {
			name = "unproved"
		}
		t.Run(name, func(t *testing.T) {
			trace := []string{}
			turns := &loopTurns{trace: &trace, uncertain: uncertain}
			deps, store := loopDependencies(t, turns, &trace)
			result, err := lifecycle.Run(context.Background(), lifecycle.Options{Session: "synthetic", MaxIterations: 1}, deps)
			record, readErr := store.Read("iteration-0001.json")
			if readErr != nil {
				t.Fatal(readErr)
			}
			joined := strings.Join(trace, "|")
			closeAt, publishAt := strings.Index(joined, "close"), strings.Index(joined, "checkpoint")
			if uncertain {
				if err == nil {
					t.Fatal("unproved cleanup admitted")
				}
				if record != nil {
					t.Fatal("terminal success persisted before owned join", record)
				}
				if publishAt >= 0 || strings.Contains(joined, "onTurnComplete") || strings.Contains(joined, "plan-complete") || strings.Contains(joined, "release") {
					t.Fatal("completion effects escaped barrier", joined)
				}
				if result.Summary != nil {
					t.Fatal("successful result escaped cleanup error", result)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if closeAt < 0 || publishAt < closeAt {
					t.Fatal("publication preceded terminal transport join", joined)
				}
				if record == nil {
					t.Fatal("joined source result lost")
				}
			}
			if strings.Count(joined, "close") != 1 {
				t.Fatal("transport close repeated", joined)
			}
		})
	}
}
func TestTerminalJournalFaultsKeepSourcePartialCommits(t *testing.T) {
	for _, fault := range []string{"checkpoint", "iteration-0001.json", "iteration-0001.log.jsonl", "continuity", "run-summary.json"} {
		t.Run(fault, func(t *testing.T) {
			trace := []string{}
			turns := &loopTurns{trace: &trace}
			deps, store := loopDependencies(t, turns, &trace)
			if fault == "checkpoint" || fault == "continuity" {
				deps.Context = loopEffects{trace: &trace, fail: fault}
			}
			summaries := 0
			deps.Store.Before = func(op string) error {
				trace = append(trace, op)
				if op == "run-summary.json" {
					summaries++
				}
				if op == fault && (op != "run-summary.json" || summaries > 1) {
					return errors.New("fixture disk failure at " + fault)
				}
				return nil
			}
			_, err := lifecycle.Run(context.Background(), lifecycle.Options{Session: "synthetic", MaxIterations: 1}, deps)
			if err == nil {
				t.Fatal("required persistence failure swallowed")
			}
			exists := func(name string) bool {
				_, e := os.Stat(filepath.Join(store.Dir(), name))
				if e != nil && !os.IsNotExist(e) {
					t.Fatal(e)
				}
				return e == nil
			}
			wantIteration := fault != "checkpoint" && fault != "iteration-0001.json"
			wantLog := fault == "continuity" || fault == "run-summary.json"
			if exists("iteration-0001.json") != wantIteration || exists("iteration-0001.log.jsonl") != wantLog {
				t.Fatal("source partial commit boundary changed", trace)
			}
			summary, e := store.Read("run-summary.json")
			if e != nil {
				t.Fatal(e)
			}
			if summary["lastOutcome"] != "" || summary["lastIteration"] != float64(0) || summary["iterationCount"] != float64(0) {
				t.Fatal("summary advanced across failed commit", summary)
			}
			joined := strings.Join(trace, "|")
			if !strings.HasSuffix(joined, "release") {
				t.Fatal("failed persistence did not release joined owner", joined)
			}
			closeAt, checkpointAt := strings.Index(joined, "close"), strings.Index(joined, "checkpoint")
			if closeAt < 0 || checkpointAt < closeAt {
				t.Fatal("terminal barrier followed publication", joined)
			}
			if strings.Contains(joined, "plan-complete") || strings.Contains(joined, "offload") {
				t.Fatal("host completion followed failed required commit", joined)
			}
		})
	}
}
