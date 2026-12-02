package views_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/status"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type finiteWatch struct {
	frames  []string
	options p.Value
	clock   *time.Time
	times   []int64
}

func (f *finiteWatch) Watch(ctx context.Context, render status.Render, options p.Value) (int, error) {
	f.options = options
	for _, ms := range f.times {
		*f.clock = time.UnixMilli(ms)
		output, err := render(ctx)
		if err != nil {
			return 0, err
		}
		f.frames = append(f.frames, output)
	}
	return 0, nil
}

func TestActualStatusWatchCadenceStallWarningsAndTemplateBytesMatchSource(t *testing.T) {
	registry := defaultRegistry()
	const nowISO = "2026-04-01T12:00:00.000Z"
	baseTime, err := time.Parse(time.RFC3339Nano, nowISO)
	if err != nil {
		t.Fatal(err)
	}
	t0 := baseTime.UnixMilli()

	candAlpha := `{"kind":"learn-eval.skill-candidate","persistedAt":"2026-04-01T11:55:00.000Z","generatedAt":"2026-04-01T11:55:00.000Z","candidate":{"skillId":"fixture-skill","scope":"repo","patchHint":"Check lockfile"},"lessonCluster":{"failureClass":"build-failure","kind":"regression","count":2},"evidence":{"sourceArtifactPath":"a.json"},"review":{"mode":"manual","status":"candidate","sourceDraftTargetId":"draft-alpha"}}`
	sessionFiles := map[string]string{
		".claude/skills/fixture-skill/SKILL.md":                                          "Original public fixture skill.\n",
		".aios/context-db/sessions/s-01/meta.json":                                       `{"sessionId":"s-01","agent":"codex-cli","status":"running","goal":"Ship status","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"}`,
		".aios/context-db/sessions/s-01/l1-checkpoints.jsonl":                            "{\"seq\":1,\"status\":\"running\",\"summary\":\"Working\"}\n",
		".aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json": candAlpha,
		".aios/context-db/sessions/s-01/death-notices.jsonl":                             "{\"type\":\"worker_died\",\"agent_id\":\"worker-2\",\"reason\":\"oom\",\"timestamp\":\"2026-04-01T11:59:30.000Z\"}\n",
	}

	const expectedTemplate = "# Skill Candidate Patch Templates\n\n" +
		"- generatedAt: 2026-04-01T12:00:00.000Z\n" +
		"- sessionId: s-01\n" +
		"- candidateCount: 1\n\n" +
		"## Candidate 1: fixture-skill / build-failure\n" +
		"- scope: repo\n" +
		"- lesson: regression x2\n" +
		"- sourceDraftTargetId: draft-alpha\n" +
		"- artifactPath: .aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json\n" +
		"- suggestedSkillFile: .claude/skills/fixture-skill/SKILL.md\n" +
		"- patchHint: Check lockfile\n\n" +
		"```diff\n" +
		"*** Begin Patch\n" +
		"*** Update File: .claude/skills/fixture-skill/SKILL.md\n" +
		"@@\n" +
		"+## Candidate: build-failure (repo) [manual-review]\n" +
		"+- Trigger: regression x2\n" +
		"+- Patch hint: Check lockfile\n" +
		"+- Evidence artifact: .aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json\n" +
		"+- Source draft target: draft-alpha\n" +
		"+- Session: s-01\n" +
		"*** End Patch\n" +
		"```\n"

	runningDispatchFiles := map[string]string{
		".aios/context-db/sessions/s-01/meta.json":                                    `{"sessionId":"s-01","agent":"codex-cli","status":"running","goal":"Ship status","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"}`,
		".aios/context-db/sessions/s-01/l1-checkpoints.jsonl":                         "{\"seq\":1,\"status\":\"running\",\"summary\":\"Working\"}\n",
		".aios/context-db/sessions/s-01/artifacts/dispatch-run-20260401T115800Z.json": `{"persistedAt":"2026-04-01T11:58:00.000Z","dispatchRun":{"ok":false,"mode":"live","executorRegistry":["local-exec"],"jobRuns":[{"jobId":"job-1","jobType":"implement","role":"builder","status":"running","workItemRefs":[]}],"finalOutputs":[]},"dispatchPlan":{"mode":"live","jobs":[{"jobId":"job-1","jobType":"implement","role":"builder"}]}}`,
	}

	const focusedHUD = "AIOS HUD (focused)\n" +
		"session=s-01 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T11:59:00.000Z\n\n" +
		"Goal: Ship status\n" +
		"Checkpoint: #1 running - Working\n\n" +
		"Dispatch: (none)\n\n\n" +
		"SkillCandidate: skill=fixture-skill scope=repo failure=build-failure lessons=2 review=manual status=candidate draft=draft-alpha source=a.json artifact=.aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json hint=\"Check lockfile\"\n\n" +
		"Warnings:\n" +
		"- No dispatch artifact found for this session yet.\n\n" +
		"Next:\n" +
		"- aios orchestrate --session s-01 --dispatch local --execute dry-run\n" +
		"- aios learn-eval --session s-01\n" +
		"- aios learn-eval --session s-01 --apply-draft draft-alpha --apply-dry-run\n"

	cases := []struct {
		name         string
		files        map[string]string
		options      string
		times        []int64
		exitCode     int
		stdout       string
		frames       []string
		loopOptions  string
		artifactPath string
		artifact     string
	}{
		{
			name:     "no-session-exit-1",
			files:    map[string]string{},
			options:  `{"provider":"codex"}`,
			exitCode: 1,
			stdout: "AIOS HUD (focused)\n" +
				"provider=codex | agent=codex-cli\n\n" +
				"Goal: (none)\n" +
				"Checkpoint: (none)\n\n" +
				"Dispatch: (none)\n\n\n\n" +
				"Warnings:\n" +
				"- No ContextDB sessions found in this repo.\n\n",
		},
		{
			name:     "single-snapshot-with-death-notices",
			files:    sessionFiles,
			options:  `{"provider":"codex"}`,
			exitCode: 0,
			stdout:   focusedHUD + "Death notices: count=1 latest=worker-2 reason=oom at=2026-04-01T11:59:30.000Z\n\n",
		},
		{
			name:         "export-template-ignores-watch-and-writes-artifact",
			files:        sessionFiles,
			options:      `{"provider":"codex","watch":true,"exportSkillCandidatePatchTemplate":true}`,
			exitCode:     0,
			artifactPath: "memory/context-db/sessions/s-01/artifacts/skill-candidate-patch-template-20260401T120000Z.md",
			artifact:     expectedTemplate,
			stdout: "[warn] team status --watch is ignored when --export-skill-candidate-patch-template is set.\n" +
				focusedHUD +
				"\nSkill Candidates:\n" +
				"- skill=fixture-skill scope=repo failure=build-failure lessons=2 review=manual/candidate draft=draft-alpha artifact=.aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json hint=\"Check lockfile\"\n" +
				"Death notices: count=1 latest=worker-2 reason=oom at=2026-04-01T11:59:30.000Z\n" +
				"Skill candidate patch template artifact: memory/context-db/sessions/s-01/artifacts/skill-candidate-patch-template-20260401T120000Z.md\n\n",
		},
		{
			name:        "watch-mode-stall-warning-cadence",
			files:       runningDispatchFiles,
			options:     `{"provider":"codex","watch":true,"intervalMs":1000}`,
			times:       []int64{t0, t0 + 1500},
			exitCode:    0,
			loopOptions: `{"intervalMs":1000,"adaptiveInterval":null}`,
			frames: []string{
				"AIOS HUD (focused)\nsession=s-01 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T11:59:00.000Z\nwatch: render=1000ms data-refresh=1000ms fast=off data-age=120000ms\n\nGoal: Ship status\nCheckpoint: #1 running - Working\n\nDispatch: blocked mode=live jobs=1 blocked=0 executors=local-exec artifact=.aios/context-db/sessions/s-01/artifacts/dispatch-run-20260401T115800Z.json\n\n\nDispatch Progress: jobs total=1 done=0 running=1 blocked=0 queued=0 completion=0%\nTool Progress: local-exec 0/1 (r=1 b=0 q=0)\n\nNext:\n- aios orchestrate --session s-01 --dispatch local --execute dry-run\n- aios learn-eval --session s-01\n",
				"AIOS HUD (focused)\nsession=s-01 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T11:59:00.000Z\nwatch: render=1000ms data-refresh=1000ms fast=off data-age=120000ms stalled=on(1500ms>=1000ms tools=local-exec:0/1(r=1 b=0 q=0))\n\nGoal: Ship status\nCheckpoint: #1 running - Working\n\nDispatch: blocked mode=live jobs=1 blocked=0 executors=local-exec artifact=.aios/context-db/sessions/s-01/artifacts/dispatch-run-20260401T115800Z.json\n\n\nDispatch Progress: jobs total=1 done=0 running=1 blocked=0 queued=0 completion=0%\nTool Progress: local-exec 0/1 (r=1 b=0 q=0)\n\nNext:\n- aios orchestrate --session s-01 --dispatch local --execute dry-run\n- aios learn-eval --session s-01\n",
			},
		},
		{
			name:        "watch-mode-fast-minimal-auto-cadence",
			files:       sessionFiles,
			options:     `{"provider":"codex","watch":true,"fast":true,"preset":"minimal","intervalMs":"auto"}`,
			times:       []int64{t0, t0 + 500, t0 + 2000},
			exitCode:    0,
			loopOptions: `{"intervalMs":250,"adaptiveInterval":{"minIntervalMs":250,"maxIntervalMs":2000,"backoffMultiplier":2}}`,
			frames: []string{
				"session=s-01 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T11:59:00.000Z\ndispatch=none skill=fixture-skill/build-failure#2\nwatch: render=auto(250-2000ms) data-refresh=auto(1000-2000ms) fast=on data-age=60000ms\n",
				"session=s-01 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T11:59:00.000Z\ndispatch=none skill=fixture-skill/build-failure#2\nwatch: render=auto(250-2000ms) data-refresh=auto(1000-2000ms) fast=on data-age=60000ms\n",
				"session=s-01 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T11:59:00.000Z\ndispatch=none skill=fixture-skill/build-failure#2\nwatch: render=auto(250-2000ms) data-refresh=auto(1000-2000ms) fast=on data-age=60000ms\n",
			},
		},
	}

	for _, row := range cases {
		t.Run(row.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, row.files)
			data := testContext(root, "AIOS_WATCH_STALLED_MS", "1000")
			defer data.Close()

			at := baseTime
			watch := &finiteWatch{clock: &at, times: row.times}
			owner := &views.Operations{
				Context:   data,
				Registry:  registry,
				Now:       func() time.Time { return at },
				CacheNow:  func() time.Time { return at },
				WatchLoop: watch,
			}
			options := parseJSON(t, row.options)
			result, err := owner.Status(context.Background(), options)
			if err != nil {
				t.Fatal(err)
			}
			if result.ExitCode != row.exitCode || result.Output != row.stdout {
				t.Fatalf("original status result/output changed\nnative=%d %q\nsource=%d %q", result.ExitCode, result.Output, row.exitCode, row.stdout)
			}
			if len(watch.frames) != len(row.frames) {
				t.Fatalf("watch frame count changed: got %d want %d", len(watch.frames), len(row.frames))
			}
			if row.loopOptions != "" {
				got, _ := p.Stringify(watch.options, 0)
				want, _ := p.Stringify(parseJSON(t, row.loopOptions), 0)
				if !bytes.Equal(got, want) {
					t.Fatalf("original watch cadence\nnative=%s\nsource=%s", got, want)
				}
			}
			for i, frame := range row.frames {
				if watch.frames[i] != frame {
					t.Fatalf("watch frame %d changed\nnative=%q\nsource=%q", i, watch.frames[i], frame)
				}
			}
			if row.artifact != "" {
				raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(row.artifactPath)))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(raw, []byte(row.artifact)) {
					t.Fatalf("original actual status template bytes changed\nnative=%q\nsource=%q", raw, row.artifact)
				}
			}
			if len(row.frames) == 0 {
				at = baseTime
				request, _ := p.Stringify(p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("op", p.Str("team-status")), p.Field("inputs", options)), 0)
				var output bytes.Buffer
				if err = cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
					t.Fatal(err)
				}
				actual, err := p.Parse(output.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				if int(actual.Get("exitCode").Num) != row.exitCode {
					t.Fatalf("original status SDK exitCode native=%v source=%d", actual.Get("exitCode"), row.exitCode)
				}
			}
		})
	}
}
