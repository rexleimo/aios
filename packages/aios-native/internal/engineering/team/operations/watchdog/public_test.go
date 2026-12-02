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
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func equalJSON(t *testing.T, actual, expected j.Value) {
	t.Helper()
	got, err := j.Stringify(actual, 0)
	if err != nil {
		t.Fatal(err)
	}
	want, err := j.Stringify(expected, 0)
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
		options   j.Value
		external  j.Value
		signals   j.Value
		state     j.Value
		cliExit   int
		cliStdout string
		checkCLI  bool
	}{
		{
			name:  "plain-session-observe",
			files: map[string]string{".aios/context-db/sessions/sess-1/meta.json": `{"sessionId":"sess-1"}`},
			stamp: freshStamp,
			options: j.Obj(
				j.Field("sessionId", j.Str("sess-1")),
			),
			external: j.Obj(j.Field("commitAgeMinutes", j.Num(3)), j.Field("cpuState", j.Str("active"))),
			signals: j.Obj(
				j.Field("sessionId", j.Str("sess-1")),
				j.Field("provider", j.Str("codex")),
				j.Field("workers", j.Num(2)),
				j.Field("paused", j.Bool(false)),
				j.Field("commitAgeMinutes", j.Num(3)),
				j.Field("fileActivityAgeMinutes", j.Num(5)),
				j.Field("logAgeMinutes", j.Num(5)),
				j.Field("cpuState", j.Str("active")),
				j.Field("workerPids", j.Arr()),
				j.Field("blockedJobs", j.Num(0)),
				j.Field("rollbackArtifacts", j.Num(0)),
			),
			state: j.Obj(
				j.Field("sessionId", j.Str("sess-1")),
				j.Field("decision", j.Str("observe")),
				j.Field("reason", j.Str("worker activity signals are fresh or inconclusive")),
				j.Field("signals", j.Obj(
					j.Field("commitAgeMinutes", j.Num(3)),
					j.Field("fileActivityAgeMinutes", j.Num(5)),
					j.Field("logAgeMinutes", j.Num(5)),
					j.Field("cpuState", j.Str("active")),
					j.Field("blockedJobs", j.Num(0)),
					j.Field("rollbackArtifacts", j.Num(0)),
					j.Field("paused", j.Bool(false)),
				)),
				j.Field("nextActions", j.Arr()),
				j.Field("readiness", j.Obj(
					j.Field("verdict", j.Str("ready")),
					j.Field("blockedReasons", j.Arr()),
					j.Field("warnings", j.Arr()),
					j.Field("nextActions", j.Arr()),
					j.Field("evidence", j.Arr()),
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
			options: j.Obj(
				j.Field("sessionId", j.Str("sess-pause")),
			),
			external: j.Obj(j.Field("commitAgeMinutes", j.Num(1)), j.Field("cpuState", j.Str("idle"))),
			signals: j.Obj(
				j.Field("sessionId", j.Str("sess-pause")),
				j.Field("provider", j.Str("codex")),
				j.Field("workers", j.Num(2)),
				j.Field("paused", j.Bool(true)),
				j.Field("commitAgeMinutes", j.Num(1)),
				j.Field("fileActivityAgeMinutes", j.Num(5)),
				j.Field("logAgeMinutes", j.Num(5)),
				j.Field("cpuState", j.Str("idle")),
				j.Field("workerPids", j.Arr()),
				j.Field("blockedJobs", j.Num(0)),
				j.Field("rollbackArtifacts", j.Num(0)),
			),
			state: j.Obj(
				j.Field("sessionId", j.Str("sess-pause")),
				j.Field("decision", j.Str("pause")),
				j.Field("reason", j.Str("pause file is present; recovery actions are suspended")),
				j.Field("signals", j.Obj(
					j.Field("commitAgeMinutes", j.Num(1)),
					j.Field("fileActivityAgeMinutes", j.Num(5)),
					j.Field("logAgeMinutes", j.Num(5)),
					j.Field("cpuState", j.Str("idle")),
					j.Field("blockedJobs", j.Num(0)),
					j.Field("rollbackArtifacts", j.Num(0)),
					j.Field("paused", j.Bool(true)),
				)),
				j.Field("nextActions", j.Arr(j.Str("Remove the session .pause file to resume watchdog recovery."))),
				j.Field("readiness", j.Obj(
					j.Field("verdict", j.Str("blocked")),
					j.Field("blockedReasons", j.Arr(j.Str("pause"))),
					j.Field("warnings", j.Arr(j.Str("pause file is present; recovery actions are suspended"))),
					j.Field("nextActions", j.Arr(j.Str("Remove the session .pause file to resume watchdog recovery."))),
					j.Field("evidence", j.Arr()),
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
			options: j.Obj(
				j.Field("sessionId", j.Str("sess-rb")),
				j.Field("provider", j.Str("claude")),
				j.Field("workers", j.Num(4)),
			),
			external: j.Obj(j.Field("commitAgeMinutes", j.Num(2)), j.Field("cpuState", j.Str("idle"))),
			signals: j.Obj(
				j.Field("sessionId", j.Str("sess-rb")),
				j.Field("provider", j.Str("claude")),
				j.Field("workers", j.Num(4)),
				j.Field("paused", j.Bool(false)),
				j.Field("commitAgeMinutes", j.Num(2)),
				j.Field("fileActivityAgeMinutes", j.Num(5)),
				j.Field("logAgeMinutes", j.Num(5)),
				j.Field("cpuState", j.Str("idle")),
				j.Field("workerPids", j.Arr(j.Num(4242), j.Num(4243), j.Num(9001))),
				j.Field("blockedJobs", j.Num(1)),
				j.Field("rollbackArtifacts", j.Num(1)),
			),
			state: j.Obj(
				j.Field("sessionId", j.Str("sess-rb")),
				j.Field("decision", j.Str("rollback")),
				j.Field("reason", j.Str("blocked jobs have pre-mutation rollback artifacts available")),
				j.Field("signals", j.Obj(
					j.Field("commitAgeMinutes", j.Num(2)),
					j.Field("fileActivityAgeMinutes", j.Num(5)),
					j.Field("logAgeMinutes", j.Num(5)),
					j.Field("cpuState", j.Str("idle")),
					j.Field("blockedJobs", j.Num(1)),
					j.Field("rollbackArtifacts", j.Num(1)),
					j.Field("paused", j.Bool(false)),
				)),
				j.Field("nextActions", j.Arr(
					j.Str("aios snapshot-rollback --session sess-rb --dry-run"),
					j.Str("aios team --resume sess-rb --retry-blocked --provider claude --workers 4 --dry-run"),
				)),
				j.Field("readiness", j.Obj(
					j.Field("verdict", j.Str("blocked")),
					j.Field("blockedReasons", j.Arr(j.Str("rollback"))),
					j.Field("warnings", j.Arr(j.Str("blocked jobs have pre-mutation rollback artifacts available"))),
					j.Field("nextActions", j.Arr(
						j.Str("aios snapshot-rollback --session sess-rb --dry-run"),
						j.Str("aios team --resume sess-rb --retry-blocked --provider claude --workers 4 --dry-run"),
					)),
					j.Field("evidence", j.Arr()),
				)),
			),
		},
		{
			name: "stale-dead-respawn-json",
			files: map[string]string{
				".aios/context-db/sessions/sess-dead/meta.json": `{"sessionId":"sess-dead"}`,
			},
			stamp: staleStamp,
			options: j.Obj(
				j.Field("sessionId", j.Str("sess-dead")),
				j.Field("json", j.Bool(true)),
			),
			external: j.Obj(j.Field("commitAgeMinutes", j.Num(60)), j.Field("cpuState", j.Str("dead"))),
			signals: j.Obj(
				j.Field("sessionId", j.Str("sess-dead")),
				j.Field("provider", j.Str("codex")),
				j.Field("workers", j.Num(2)),
				j.Field("paused", j.Bool(false)),
				j.Field("commitAgeMinutes", j.Num(60)),
				j.Field("fileActivityAgeMinutes", j.Num(60)),
				j.Field("logAgeMinutes", j.Num(60)),
				j.Field("cpuState", j.Str("dead")),
				j.Field("workerPids", j.Arr()),
				j.Field("blockedJobs", j.Num(0)),
				j.Field("rollbackArtifacts", j.Num(0)),
			),
			state: j.Obj(
				j.Field("sessionId", j.Str("sess-dead")),
				j.Field("decision", j.Str("respawn")),
				j.Field("reason", j.Str("all worker activity signals are stale and the worker process is dead")),
				j.Field("signals", j.Obj(
					j.Field("commitAgeMinutes", j.Num(60)),
					j.Field("fileActivityAgeMinutes", j.Num(60)),
					j.Field("logAgeMinutes", j.Num(60)),
					j.Field("cpuState", j.Str("dead")),
					j.Field("blockedJobs", j.Num(0)),
					j.Field("rollbackArtifacts", j.Num(0)),
					j.Field("paused", j.Bool(false)),
				)),
				j.Field("nextActions", j.Arr(j.Str("aios team --resume sess-dead --retry-blocked --provider codex --workers 2 --dry-run"))),
				j.Field("readiness", j.Obj(
					j.Field("verdict", j.Str("warning")),
					j.Field("blockedReasons", j.Arr()),
					j.Field("warnings", j.Arr(j.Str("all worker activity signals are stale and the worker process is dead"))),
					j.Field("nextActions", j.Arr(j.Str("aios team --resume sess-dead --retry-blocked --provider codex --workers 2 --dry-run"))),
					j.Field("evidence", j.Arr()),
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
			owner := &views.Operations{Context: data, Now: func() time.Time { return at }, WatchdogObservations: func(ctx context.Context, request j.Value) (j.Value, error) {
				calls++
				equalJSON(t, request.Get("workerPids"), tc.signals.Get("workerPids"))
				return tc.external, nil
			}}
			for _, op := range []string{"team-watchdog-signals", "team-watchdog-state"} {
				request, _ := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str(op)), j.Field("inputs", tc.options)), 0)
				var output bytes.Buffer
				if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
					t.Fatal(err)
				}
				actual, err := j.Parse(output.Bytes())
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
					got, err := j.Parse(output.Bytes())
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
