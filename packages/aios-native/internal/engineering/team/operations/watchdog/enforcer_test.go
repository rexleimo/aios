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
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestActualEnforcerPublicSDKCanonicalSignalsTelemetryAndOriginalLoop(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("TEAM_COMPLETION_WATCHDOG_FIXTURES"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	plain := j.Value{}
	for _, row := range fixture.Get("cases").Items {
		if row.Get("name").Text == "plain-session" {
			plain = row
		}
	}
	for _, row := range fixture.Get("enforcers").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			root := t.TempDir()
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
			defer data.Close()
			if err := data.Open(); err != nil {
				t.Fatal(err)
			}
			if _, err := data.Data.CreateSession(context.Background(), contextdb.Record{"sessionId": "synthetic", "agent": "codex", "project": "fixture", "goal": "actual enforcer telemetry"}); err != nil {
				t.Fatal(err)
			}
			copyFiles(t, plain.Get("nativeRoot").Text, root)
			stamp := time.UnixMilli(int64(row.Get("nowMs").Num) - 3600000)
			if err := filepath.Walk(root, func(file string, _ os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				return os.Chtimes(file, stamp, stamp)
			}); err != nil {
				t.Fatal(err)
			}
			at := time.UnixMilli(int64(row.Get("nowMs").Num))
			var logs bytes.Buffer
			waits := j.Arr()
			owner := &views.Operations{Context: data, Now: func() time.Time { return at }, EnforcerOutput: &logs, EnforcerWait: func(_ context.Context, d time.Duration) error {
				waits.Items = append(waits.Items, j.Num(float64(d.Milliseconds())))
				return nil
			}, WatchdogObservations: func(context.Context, j.Value) (j.Value, error) { return plain.Get("externalFactsOnly"), nil }}
			request, _ := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str("todo-enforcer-loop")), j.Field("inputs", j.Obj(j.Field("options", row.Get("options"))))), 0)
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			actual, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			equalJSON(t, actual, row.Get("expected"))
			equalJSON(t, waits, row.Get("waits"))
			expected := ""
			for _, line := range row.Get("logs").Items {
				expected += line.Text + "\n"
			}
			if logs.String() != expected {
				t.Fatal("original enforcer logs changed", logs.String(), expected)
			}
			events, err := os.ReadFile(filepath.Join(root, ".aios/context-db/sessions/synthetic/l2-events.jsonl"))
			if row.Get("name").Text != "one-actual-nudge" {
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
			event, err := j.Parse([]byte(lines[0]))
			if err != nil {
				t.Fatal(err)
			}
			if event.Get("kind").Text != "enforcer.nudge" || event.Get("role").Text != "system" || !strings.Contains(event.Get("text").JSString(), "nudgeCount") {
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
			owner := &views.Operations{Context: data, Now: func() time.Time { return at }, WatchdogObservations: func(context.Context, j.Value) (j.Value, error) {
				return j.Obj(j.Field("commitAgeMinutes", j.Num(60)), j.Field("cpuState", j.Str("dead"))), nil
			}, EnforcerTelemetry: func(context.Context, j.Value) error {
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
	owner := &views.Operations{Context: data, Now: func() time.Time { return at }, WatchdogObservations: func(context.Context, j.Value) (j.Value, error) {
		return j.Obj(j.Field("commitAgeMinutes", j.Num(60)), j.Field("cpuState", j.Str("dead"))), nil
	}, EnforcerTelemetry: func(context.Context, j.Value) error { return nil }}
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
