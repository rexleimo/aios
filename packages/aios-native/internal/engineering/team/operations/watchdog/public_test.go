package watchdog_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func equalJSON(t *testing.T, actual, expected p.Value) {
	t.Helper()
	got, err := p.Stringify(actual, 0)
	if err != nil {
		t.Fatal(err)
	}
	want, err := p.Stringify(expected, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("native=%s\nsource=%s", got, want)
	}
}

func writeFixtureTree(t *testing.T, root string, files map[string]string, stamp time.Time) {
	t.Helper()
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := filepath.Walk(root, func(file string, _ os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(file, stamp, stamp)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestActualWatchdogCanonicalFilesystemAndPublicSDKAgainstOriginal(t *testing.T) {
	const nowMS int64 = 1_700_000_000_000
	staleStamp := time.UnixMilli(nowMS - 60*60*1000)
	freshStamp := time.UnixMilli(nowMS - 5*60*1000)

	cases := []struct {
		name      string
		files     map[string]string
		stamp     time.Time
		options   p.Value
		external  p.Value
		signals   p.Value
		state     p.Value
		cliExit   int
		cliStdout string
		checkCLI  bool
	}{
		{
			name:  "plain-session-observe",
			files: map[string]string{".aios/context-db/sessions/sess-1/meta.json": `{"sessionId":"sess-1"}`},
			stamp: freshStamp,
			options: p.Obj(
				p.Field("sessionId", p.Str("sess-1")),
			),
			external: p.Obj(p.Field("commitAgeMinutes", p.Num(3)), p.Field("cpuState", p.Str("active"))),
			signals: p.Obj(
				p.Field("sessionId", p.Str("sess-1")),
				p.Field("provider", p.Str("codex")),
				p.Field("workers", p.Num(2)),
				p.Field("paused", p.Bool(false)),
				p.Field("commitAgeMinutes", p.Num(3)),
				p.Field("fileActivityAgeMinutes", p.Num(5)),
				p.Field("logAgeMinutes", p.Num(5)),
				p.Field("cpuState", p.Str("active")),
				p.Field("workerPids", p.Arr()),
				p.Field("blockedJobs", p.Num(0)),
				p.Field("rollbackArtifacts", p.Num(0)),
			),
			state: p.Obj(
				p.Field("sessionId", p.Str("sess-1")),
				p.Field("decision", p.Str("observe")),
				p.Field("reason", p.Str("worker activity signals are fresh or inconclusive")),
				p.Field("signals", p.Obj(
					p.Field("commitAgeMinutes", p.Num(3)),
					p.Field("fileActivityAgeMinutes", p.Num(5)),
					p.Field("logAgeMinutes", p.Num(5)),
					p.Field("cpuState", p.Str("active")),
					p.Field("blockedJobs", p.Num(0)),
					p.Field("rollbackArtifacts", p.Num(0)),
					p.Field("paused", p.Bool(false)),
				)),
				p.Field("nextActions", p.Arr()),
				p.Field("readiness", p.Obj(
					p.Field("verdict", p.Str("ready")),
					p.Field("blockedReasons", p.Arr()),
					p.Field("warnings", p.Arr()),
					p.Field("nextActions", p.Arr()),
					p.Field("evidence", p.Arr()),
				)),
			),
			checkCLI:  true,
			cliExit:   0,
			cliStdout: "AIOS Team Watchdog: sess-1\nDecision: observe\nReadiness: ready\nReason: worker activity signals are fresh or inconclusive\n\n",
		},
		{
			name:  "paused-session",
			files: map[string]string{".aios/context-db/sessions/sess-pause/.pause": ""},
			stamp: freshStamp,
			options: p.Obj(
				p.Field("sessionId", p.Str("sess-pause")),
			),
			external: p.Obj(p.Field("commitAgeMinutes", p.Num(1)), p.Field("cpuState", p.Str("idle"))),
			signals: p.Obj(
				p.Field("sessionId", p.Str("sess-pause")),
				p.Field("provider", p.Str("codex")),
				p.Field("workers", p.Num(2)),
				p.Field("paused", p.Bool(true)),
				p.Field("commitAgeMinutes", p.Num(1)),
				p.Field("fileActivityAgeMinutes", p.Num(5)),
				p.Field("logAgeMinutes", p.Num(5)),
				p.Field("cpuState", p.Str("idle")),
				p.Field("workerPids", p.Arr()),
				p.Field("blockedJobs", p.Num(0)),
				p.Field("rollbackArtifacts", p.Num(0)),
			),
			state: p.Obj(
				p.Field("sessionId", p.Str("sess-pause")),
				p.Field("decision", p.Str("pause")),
				p.Field("reason", p.Str("pause file is present; recovery actions are suspended")),
				p.Field("signals", p.Obj(
					p.Field("commitAgeMinutes", p.Num(1)),
					p.Field("fileActivityAgeMinutes", p.Num(5)),
					p.Field("logAgeMinutes", p.Num(5)),
					p.Field("cpuState", p.Str("idle")),
					p.Field("blockedJobs", p.Num(0)),
					p.Field("rollbackArtifacts", p.Num(0)),
					p.Field("paused", p.Bool(true)),
				)),
				p.Field("nextActions", p.Arr(p.Str("Remove the session .pause file to resume watchdog recovery."))),
				p.Field("readiness", p.Obj(
					p.Field("verdict", p.Str("blocked")),
					p.Field("blockedReasons", p.Arr(p.Str("pause"))),
					p.Field("warnings", p.Arr(p.Str("pause file is present; recovery actions are suspended"))),
					p.Field("nextActions", p.Arr(p.Str("Remove the session .pause file to resume watchdog recovery."))),
					p.Field("evidence", p.Arr()),
				)),
			),
			checkCLI:  true,
			cliExit:   0,
			cliStdout: "AIOS Team Watchdog: sess-pause\nDecision: pause\nReadiness: blocked\nReason: pause file is present; recovery actions are suspended\nNext actions:\n- Remove the session .pause file to resume watchdog recovery.\n\n",
		},
		{
			name: "blocked-jobs-with-pids-and-rollback",
			files: map[string]string{
				".aios/context-db/sessions/sess-rb/artifacts/dispatch-run-001.json":      `{"dispatchRun":{"jobRuns":[{"status":"blocked","pid":4242},{"status":"done","pid":4243}]}}`,
				".aios/context-db/sessions/sess-rb/workers/w1.pid":                       "9001 4242",
				".aios/context-db/sessions/sess-rb/artifacts/pre-mutation/manifest.json": `{"id":"snap-1"}`,
			},
			stamp: freshStamp,
			options: p.Obj(
				p.Field("sessionId", p.Str("sess-rb")),
				p.Field("provider", p.Str("claude")),
				p.Field("workers", p.Num(4)),
			),
			external: p.Obj(p.Field("commitAgeMinutes", p.Num(2)), p.Field("cpuState", p.Str("idle"))),
			signals: p.Obj(
				p.Field("sessionId", p.Str("sess-rb")),
				p.Field("provider", p.Str("claude")),
				p.Field("workers", p.Num(4)),
				p.Field("paused", p.Bool(false)),
				p.Field("commitAgeMinutes", p.Num(2)),
				p.Field("fileActivityAgeMinutes", p.Num(5)),
				p.Field("logAgeMinutes", p.Num(5)),
				p.Field("cpuState", p.Str("idle")),
				p.Field("workerPids", p.Arr(p.Num(4242), p.Num(4243), p.Num(9001))),
				p.Field("blockedJobs", p.Num(1)),
				p.Field("rollbackArtifacts", p.Num(1)),
			),
			state: p.Obj(
				p.Field("sessionId", p.Str("sess-rb")),
				p.Field("decision", p.Str("rollback")),
				p.Field("reason", p.Str("blocked jobs have pre-mutation rollback artifacts available")),
				p.Field("signals", p.Obj(
					p.Field("commitAgeMinutes", p.Num(2)),
					p.Field("fileActivityAgeMinutes", p.Num(5)),
					p.Field("logAgeMinutes", p.Num(5)),
					p.Field("cpuState", p.Str("idle")),
					p.Field("blockedJobs", p.Num(1)),
					p.Field("rollbackArtifacts", p.Num(1)),
					p.Field("paused", p.Bool(false)),
				)),
				p.Field("nextActions", p.Arr(
					p.Str("aios snapshot-rollback --session sess-rb --dry-run"),
					p.Str("aios team --resume sess-rb --retry-blocked --provider claude --workers 4 --dry-run"),
				)),
				p.Field("readiness", p.Obj(
					p.Field("verdict", p.Str("blocked")),
					p.Field("blockedReasons", p.Arr(p.Str("rollback"))),
					p.Field("warnings", p.Arr(p.Str("blocked jobs have pre-mutation rollback artifacts available"))),
					p.Field("nextActions", p.Arr(
						p.Str("aios snapshot-rollback --session sess-rb --dry-run"),
						p.Str("aios team --resume sess-rb --retry-blocked --provider claude --workers 4 --dry-run"),
					)),
					p.Field("evidence", p.Arr()),
				)),
			),
		},
		{
			name: "stale-dead-respawn-json",
			files: map[string]string{
				".aios/context-db/sessions/sess-dead/meta.json": `{"sessionId":"sess-dead"}`,
			},
			stamp: staleStamp,
			options: p.Obj(
				p.Field("sessionId", p.Str("sess-dead")),
				p.Field("json", p.Bool(true)),
			),
			external: p.Obj(p.Field("commitAgeMinutes", p.Num(60)), p.Field("cpuState", p.Str("dead"))),
			signals: p.Obj(
				p.Field("sessionId", p.Str("sess-dead")),
				p.Field("provider", p.Str("codex")),
				p.Field("workers", p.Num(2)),
				p.Field("paused", p.Bool(false)),
				p.Field("commitAgeMinutes", p.Num(60)),
				p.Field("fileActivityAgeMinutes", p.Num(60)),
				p.Field("logAgeMinutes", p.Num(60)),
				p.Field("cpuState", p.Str("dead")),
				p.Field("workerPids", p.Arr()),
				p.Field("blockedJobs", p.Num(0)),
				p.Field("rollbackArtifacts", p.Num(0)),
			),
			state: p.Obj(
				p.Field("sessionId", p.Str("sess-dead")),
				p.Field("decision", p.Str("respawn")),
				p.Field("reason", p.Str("all worker activity signals are stale and the worker process is dead")),
				p.Field("signals", p.Obj(
					p.Field("commitAgeMinutes", p.Num(60)),
					p.Field("fileActivityAgeMinutes", p.Num(60)),
					p.Field("logAgeMinutes", p.Num(60)),
					p.Field("cpuState", p.Str("dead")),
					p.Field("blockedJobs", p.Num(0)),
					p.Field("rollbackArtifacts", p.Num(0)),
					p.Field("paused", p.Bool(false)),
				)),
				p.Field("nextActions", p.Arr(p.Str("aios team --resume sess-dead --retry-blocked --provider codex --workers 2 --dry-run"))),
				p.Field("readiness", p.Obj(
					p.Field("verdict", p.Str("warning")),
					p.Field("blockedReasons", p.Arr()),
					p.Field("warnings", p.Arr(p.Str("all worker activity signals are stale and the worker process is dead"))),
					p.Field("nextActions", p.Arr(p.Str("aios team --resume sess-dead --retry-blocked --provider codex --workers 2 --dry-run"))),
					p.Field("evidence", p.Arr()),
				)),
			),
			checkCLI: true,
			cliExit:  0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFixtureTree(t, root, tc.files, tc.stamp)
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
			defer data.Close()
			at := time.UnixMilli(nowMS)
			calls := 0
			owner := &views.Operations{Context: data, Now: func() time.Time { return at }, WatchdogObservations: func(ctx context.Context, request p.Value) (p.Value, error) {
				calls++
				equalJSON(t, request.Get("workerPids"), tc.signals.Get("workerPids"))
				return tc.external, nil
			}}
			for _, op := range []string{"team-watchdog-signals", "team-watchdog-state"} {
				request, _ := p.Stringify(p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("op", p.Str(op)), p.Field("inputs", tc.options)), 0)
				var output bytes.Buffer
				if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
					t.Fatal(err)
				}
				actual, err := p.Parse(output.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				expected := tc.state
				if op == "team-watchdog-signals" {
					expected = tc.signals
				}
				equalJSON(t, actual, expected)
			}
			if calls != 2 {
				t.Fatal("observations not reached through actual public SDK", calls)
			}
			if tc.checkCLI {
				args := []string{"watchdog"}
				if session := tc.options.Get("sessionId"); session.Truthy() {
					args = append(args, "--session", session.Text)
				}
				if tc.options.Get("json").Bool {
					args = append(args, "--json")
				}
				var output bytes.Buffer
				err := cli.Run(context.Background(), "team", args, bytes.NewReader(nil), cli.Config{Workspace: root, Installation: root, Output: &output, Application: team.Application{Operations: owner}})
				exit := 0
				var status interface{ ExitCode() int }
				if err != nil {
					if !errors.As(err, &status) {
						t.Fatal(err)
					}
					exit = status.ExitCode()
				}
				if exit != tc.cliExit {
					t.Fatalf("watchdog CLI exit=%d want=%d", exit, tc.cliExit)
				}
				if tc.options.Get("json").Bool {
					got, err := p.Parse(output.Bytes())
					if err != nil {
						t.Fatal(err)
					}
					equalJSON(t, got, tc.state)
				} else if output.String() != tc.cliStdout {
					t.Fatalf("watchdog CLI output changed\ngot=%q\nwant=%q", output.String(), tc.cliStdout)
				}
			}
		})
	}
}
