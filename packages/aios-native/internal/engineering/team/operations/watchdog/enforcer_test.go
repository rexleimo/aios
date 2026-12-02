package watchdog_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestActualEnforcerPublicSDKCanonicalSignalsTelemetryAndOriginalLoop(t *testing.T) {
	const nowMS int64 = 1_700_000_000_000
	cases := []struct {
		name      string
		options   p.Value
		external  p.Value
		expected  p.Value
		waits     p.Value
		logs      []string
		wantNudge bool
	}{
		{
			name: "one-actual-nudge",
			options: p.Obj(
				p.Field("sessionId", p.Str("synthetic")),
				p.Field("maxIterations", p.Num(1)),
				p.Field("checkIntervalSeconds", p.Num(5)),
				p.Field("idleThresholdSeconds", p.Num(120)),
				p.Field("maxNudgeCount", p.Num(3)),
			),
			external: p.Obj(
				p.Field("commitAgeMinutes", p.Num(60)),
				p.Field("cpuState", p.Str("dead")),
			),
			expected: p.Obj(
				p.Field("exitCode", p.Num(0)),
				p.Field("action", p.Str("completed")),
				p.Field("nudgeCount", p.Num(1)),
			),
			waits: p.Arr(p.Num(5000)),
			logs: []string{
				"[todo-enforcer] agent idle for 3600s (threshold=120s), sending nudge 1/3",
				"[todo-enforcer] nudge: You appear to be idle. Review your current task and continue working.",
			},
			wantNudge: true,
		},
		{
			name: "active-resets-no-nudge",
			options: p.Obj(
				p.Field("sessionId", p.Str("synthetic")),
				p.Field("maxIterations", p.Num(1)),
				p.Field("initialNudgeCount", p.Num(2)),
				p.Field("checkIntervalSeconds", p.Num(7)),
			),
			external: p.Obj(
				p.Field("commitAgeMinutes", p.Num(60)),
				p.Field("cpuState", p.Str("active")),
			),
			expected: p.Obj(
				p.Field("exitCode", p.Num(0)),
				p.Field("action", p.Str("completed")),
				p.Field("nudgeCount", p.Num(0)),
			),
			waits: p.Arr(p.Num(7000)),
		},
		{
			name: "blocked-at-max-nudges",
			options: p.Obj(
				p.Field("sessionId", p.Str("synthetic")),
				p.Field("maxIterations", p.Num(2)),
				p.Field("initialNudgeCount", p.Num(3)),
				p.Field("maxNudgeCount", p.Num(3)),
				p.Field("checkIntervalSeconds", p.Num(5)),
				p.Field("idleThresholdSeconds", p.Num(120)),
			),
			external: p.Obj(
				p.Field("commitAgeMinutes", p.Num(60)),
				p.Field("cpuState", p.Str("dead")),
			),
			expected: p.Obj(
				p.Field("exitCode", p.Num(2)),
				p.Field("action", p.Str("blocked")),
				p.Field("nudgeCount", p.Num(3)),
				p.Field("idleState", p.Obj(
					p.Field("isIdle", p.Bool(true)),
					p.Field("idleSeconds", p.Num(3600)),
					p.Field("thresholdSeconds", p.Num(120)),
					p.Field("signals", p.Obj(
						p.Field("commitAgeMs", p.Num(3600000)),
						p.Field("fileAgeMs", p.Num(3600000)),
						p.Field("logAgeMs", p.Num(3600000)),
						p.Field("cpuActive", p.Bool(false)),
					)),
				)),
			),
			waits: p.Arr(),
			logs: []string{
				"[todo-enforcer] agent idle after 3 nudges (max=3), escalating to blocked",
				"[todo-enforcer] BLOCKED: Agent has been idle for 3600s after 3 nudges. Operator intervention required.",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
			defer data.Close()
			if err := data.Open(); err != nil {
				t.Fatal(err)
			}
			if _, err := data.Data.CreateSession(context.Background(), contextdb.Record{"sessionId": "synthetic", "agent": "codex", "project": "fixture", "goal": "actual enforcer telemetry"}); err != nil {
				t.Fatal(err)
			}
			stamp := time.UnixMilli(nowMS - 3600000)
			if err := filepath.Walk(root, func(file string, _ os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				return os.Chtimes(file, stamp, stamp)
			}); err != nil {
				t.Fatal(err)
			}
			at := time.UnixMilli(nowMS)
			var logs bytes.Buffer
			waits := p.Arr()
			owner := &views.Operations{Context: data, Now: func() time.Time { return at }, EnforcerOutput: &logs, EnforcerWait: func(_ context.Context, d time.Duration) error {
				waits.Items = append(waits.Items, p.Num(float64(d.Milliseconds())))
				return nil
			}, WatchdogObservations: func(context.Context, p.Value) (p.Value, error) { return tc.external, nil }}
			request, _ := p.Stringify(p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("op", p.Str("todo-enforcer-loop")), p.Field("inputs", p.Obj(p.Field("options", tc.options)))), 0)
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			actual, err := p.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			equalJSON(t, actual, tc.expected)
			equalJSON(t, waits, tc.waits)
			expectedLogs := ""
			for _, line := range tc.logs {
				expectedLogs += line + "\n"
			}
			if logs.String() != expectedLogs {
				t.Fatalf("enforcer logs changed\ngot=%q\nwant=%q", logs.String(), expectedLogs)
			}
			events, err := os.ReadFile(filepath.Join(root, ".aios/context-db/sessions/synthetic/l2-events.jsonl"))
			if !tc.wantNudge {
				if err == nil && len(events) > 0 {
					t.Fatal("non-nudge path wrote telemetry", string(events))
				}
				return
			}
			if err != nil {
				t.Fatal("canonical nudge telemetry missing", err)
			}
			lines := strings.Split(strings.TrimSpace(string(events)), "\n")
			if len(lines) != 1 {
				t.Fatal("canonical nudge count changed", len(lines))
			}
			event, err := p.Parse([]byte(lines[0]))
			if err != nil {
				t.Fatal(err)
			}
			if event.Get("kind").Text != "enforcer.nudge" || event.Get("role").Text != "system" || !strings.Contains(event.Get("text").String(), "nudgeCount") {
				t.Fatal("canonical telemetry did not contain nudge", string(events))
			}
		})
	}
}

func TestEnforcerPublicSDKBestEffortTelemetryAndWaitCancellationKeepOriginalError(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(map[bool]string{false: "telemetry", true: "cancelled-wait"}[cancelled], func(t *testing.T) {
			root := t.TempDir()
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios")}}
			defer data.Close()
			at := time.Now().Add(2 * time.Hour)
			sentinel := errors.New("original enforcer wait cancellation")
			telemetryCalls := 0
			owner := &views.Operations{Context: data, Now: func() time.Time { return at }, WatchdogObservations: func(context.Context, p.Value) (p.Value, error) {
				return p.Obj(p.Field("commitAgeMinutes", p.Num(60)), p.Field("cpuState", p.Str("dead"))), nil
			}, EnforcerTelemetry: func(context.Context, p.Value) error {
				telemetryCalls++
				return errors.New("best effort telemetry rejection")
			}, EnforcerWait: func(context.Context, time.Duration) error {
				if cancelled {
					return sentinel
				}
				return nil
			}}
			request := []byte(`{"schemaVersion":1,"op":"todo-enforcer-loop","inputs":{"options":{"maxIterations":1}}}`)
			var output bytes.Buffer
			err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner})
			if telemetryCalls != 1 {
				t.Fatal("nudge not observed", telemetryCalls)
			}
			if cancelled {
				if !errors.Is(err, sentinel) || output.Len() != 0 {
					t.Fatal("cancelled wait published success or flattened original error", err, output.String())
				}
			} else if err != nil {
				t.Fatal("best effort telemetry stopped actual loop", err)
			}
		})
	}
}

func TestEnforcerNativeTimerCancellationAndWatchdogMissingPortDoNotPublishSuccess(t *testing.T) {
	root := t.TempDir()
	data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios")}}
	defer data.Close()
	at := time.Now().Add(2 * time.Hour)
	owner := &views.Operations{Context: data, Now: func() time.Time { return at }, WatchdogObservations: func(context.Context, p.Value) (p.Value, error) {
		return p.Obj(p.Field("commitAgeMinutes", p.Num(60)), p.Field("cpuState", p.Str("dead"))), nil
	}, EnforcerTelemetry: func(context.Context, p.Value) error { return nil }}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	var output bytes.Buffer
	started := time.Now()
	err := cli.SDK(ctx, bytes.NewBufferString(`{"schemaVersion":1,"op":"todo-enforcer-loop","inputs":{"options":{"maxIterations":1}}}`), &output, team.Application{Operations: owner})
	if !errors.Is(err, context.DeadlineExceeded) || output.Len() != 0 || time.Since(started) > time.Second {
		t.Fatal("native enforcer timer did not cancel and join", err, output.String(), time.Since(started))
	}
	owner.WatchdogObservations = nil
	err = cli.SDK(context.Background(), bytes.NewBufferString(`{"schemaVersion":1,"op":"team-watchdog-state","inputs":{}}`), &output, team.Application{Operations: owner})
	if err == nil || err.Error() != "canonical Team watchdog observations binding unavailable" || output.Len() != 0 {
		t.Fatal("missing observation owner created success", err, output.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".aios")); !os.IsNotExist(err) {
		t.Fatal("read-only observation created state", err)
	}
}
