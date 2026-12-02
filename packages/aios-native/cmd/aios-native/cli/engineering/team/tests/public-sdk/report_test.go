package team_test

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type reportCase struct {
	name     string
	input    string
	expected string
}

const noSessionReport = `ORCHESTRATION BLUEPRINT: feature
Task: Untitled task
Description: Plan implementation first, then execute, then review quality and security in parallel.

Phases:
- [sequential] Planner: Clarify scope, risks, dependencies, and execution order before code changes.
- [sequential] Implementer: Own code changes inside the agreed file scope and report concrete results.
- [parallel] Reviewer: Review correctness, regressions, maintainability, and test coverage.
- [parallel] Security Reviewer: Review auth, data handling, secrets, injection risks, and unsafe automation.

Work-Item Plan:
- items=1
- [general] wi.1 Untitled task dependsOn=(none)

Effective Dispatch Policy:
- status=ready parallelism=parallel-with-merge-gate
- blockers=(none)
- advisories=(none)
- executor preferences:
  - local-phase confidence=observed observed=4
  - local-merge-gate confidence=observed observed=1
- note=Observed dispatch evidence is available for the current executor path.

Executor Capability Manifest:
- mode=dry-run runtime=local-dry-run
- summary read=yes write=no network=no browser=no sideEffect=no
- local-phase jobs=4 read=yes write=no network=no browser=no sideEffect=no
  - note=Dry-run mode is simulation-only and does not mutate workspace files.
- local-merge-gate jobs=1 read=yes write=no network=no browser=no sideEffect=no
  - note=Dry-run mode is simulation-only and does not mutate workspace files.

Local Dispatch Skeleton:
- mode=local ready=false jobs=5
- executors=local-phase, local-merge-gate
- note=Skeleton only; no model runtime is invoked.
- workItems=1
- workItemQueue maxParallel=2 entries=1
- [phase] phase.plan role=planner dependsOn=(root) executor=local-phase
- [phase] phase.implement role=implementer dependsOn=phase.plan executor=local-phase
- [phase] phase.review role=reviewer dependsOn=phase.implement executor=local-phase
- [phase] phase.security role=security-reviewer dependsOn=phase.implement executor=local-phase
- [merge-gate] merge.final-checks role=merge-gate dependsOn=phase.review, phase.security executor=local-merge-gate

Local Dispatch Run:
- mode=dry-run ok=true jobs=5
- runtime=local-dry-run executionMode=dry-run
- executors=local-phase, local-merge-gate
- [simulated] phase.plan output=handoff
- [simulated] phase.implement output=handoff
- [simulated] phase.review output=handoff
- [simulated] phase.security output=handoff
- [simulated] merge.final-checks output=merged-handoff

Dispatch Evidence:
- persisted=false
- mode=contextdb
- reason=session-required

Work-Item Telemetry:
- schemaVersion=1
- totals total=5 queued=0 running=0 blocked=0 done=5
- blockedByType merge-gate=0/1, phase=0/4

Dispatch Insights:
- status=clear score=100
- runtime=local-dry-run executionMode=dry-run mode=dry-run
- signal info dispatch.clear: Dispatch completed without blocking harness signals.
- action run-learn-eval: Run learn-eval to convert this dispatch evidence into trend recommendations.

Merge Gate:
- Block on handoff status = blocked|needs-input
- Block when read-only roles report filesTouched
- Block on overlapping file ownership across parallel outputs
- Merge only findings and recommendations when ownership is clean
`

func sourceReports(t *testing.T) []reportCase {
	t.Helper()
	return []reportCase{
		{
			name: "no-session",
			input: `{
				"blueprint":"feature",
				"taskTitle":"Untitled task",
				"description":"Plan implementation first, then execute, then review quality and security in parallel.",
				"phases":[
					{"mode":"sequential","label":"Planner","responsibility":"Clarify scope, risks, dependencies, and execution order before code changes."},
					{"mode":"sequential","label":"Implementer","responsibility":"Own code changes inside the agreed file scope and report concrete results."},
					{"mode":"parallel","label":"Reviewer","responsibility":"Review correctness, regressions, maintainability, and test coverage."},
					{"mode":"parallel","label":"Security Reviewer","responsibility":"Review auth, data handling, secrets, injection risks, and unsafe automation."}
				],
				"workItems":[{"itemId":"wi.1","type":"general","title":"Untitled task","dependsOn":[]}],
				"effectiveDispatchPolicy":{
					"status":"ready","parallelism":"parallel-with-merge-gate","blockerIds":[],"advisoryIds":[],
					"executorPreferences":[
						{"executor":"local-phase","confidence":"observed","observedCount":4},
						{"executor":"local-merge-gate","confidence":"observed","observedCount":1}
					],
					"notes":["Observed dispatch evidence is available for the current executor path."]
				},
				"executorCapabilityManifest":{
					"executionMode":"dry-run","runtimeId":"local-dry-run",
					"executors":[
						{"id":"local-phase","jobCount":4,"capabilities":{"read":"yes","write":"no","network":"no","browser":"no","sideEffect":"no"},"notes":["Dry-run mode is simulation-only and does not mutate workspace files."]},
						{"id":"local-merge-gate","jobCount":1,"capabilities":{"read":"yes","write":"no","network":"no","browser":"no","sideEffect":"no"},"notes":["Dry-run mode is simulation-only and does not mutate workspace files."]}
					]
				},
				"dispatchPlan":{
					"mode":"local","readyForExecution":false,"executorRegistry":["local-phase","local-merge-gate"],
					"notes":["Skeleton only; no model runtime is invoked."],
					"workItems":[{"itemId":"wi.1"}],
					"workItemQueue":{"enabled":true,"maxParallel":2,"entries":[{"itemId":"wi.1"}]},
					"jobs":[
						{"jobType":"phase","jobId":"phase.plan","role":"planner","dependsOn":[],"launchSpec":{"executor":"local-phase"}},
						{"jobType":"phase","jobId":"phase.implement","role":"implementer","dependsOn":["phase.plan"],"launchSpec":{"executor":"local-phase"}},
						{"jobType":"phase","jobId":"phase.review","role":"reviewer","dependsOn":["phase.implement"],"launchSpec":{"executor":"local-phase"}},
						{"jobType":"phase","jobId":"phase.security","role":"security-reviewer","dependsOn":["phase.implement"],"launchSpec":{"executor":"local-phase"}},
						{"jobType":"merge-gate","jobId":"merge.final-checks","role":"merge-gate","dependsOn":["phase.review","phase.security"],"launchSpec":{"executor":"local-merge-gate"}}
					]
				},
				"dispatchRun":{
					"mode":"dry-run","ok":true,"runtime":{"id":"local-dry-run","executionMode":"dry-run"},
					"executorRegistry":["local-phase","local-merge-gate"],
					"jobRuns":[
						{"status":"simulated","jobId":"phase.plan","output":{"outputType":"handoff"}},
						{"status":"simulated","jobId":"phase.implement","output":{"outputType":"handoff"}},
						{"status":"simulated","jobId":"phase.review","output":{"outputType":"handoff"}},
						{"status":"simulated","jobId":"phase.security","output":{"outputType":"handoff"}},
						{"status":"simulated","jobId":"merge.final-checks","output":{"outputType":"merged-handoff"}}
					]
				},
				"dispatchEvidence":{"persisted":false,"mode":"contextdb","reason":"session-required"},
				"workItemTelemetry":{
					"schemaVersion":1,
					"totals":{"total":5,"queued":0,"running":0,"blocked":0,"done":5},
					"items":[
						{"itemType":"phase","status":"done"},{"itemType":"phase","status":"done"},
						{"itemType":"phase","status":"done"},{"itemType":"phase","status":"done"},
						{"itemType":"merge-gate","status":"done"}
					]
				},
				"dispatchInsights":{
					"status":"clear","score":100,"runtime":{"id":"local-dry-run","executionMode":"dry-run","mode":"dry-run"},
					"signals":[{"severity":"info","id":"dispatch.clear","message":"Dispatch completed without blocking harness signals."}],
					"suggestedActions":[{"id":"run-learn-eval","label":"Run learn-eval to convert this dispatch evidence into trend recommendations."}]
				}
			}`,
			expected: noSessionReport,
		},
		{
			name: "utf16-and-overlay-sections",
			input: `{
				"blueprint":"bugfix",
				"taskTitle":"修复 🚀 surrogate title",
				"description":"Bugfix blueprint",
				"contextSummary":"Context with 中文字段 and 🧪",
				"phases":[{"mode":"serial","label":"Implementer","responsibility":"Fix root cause"}],
				"learnEvalOverlay":{
					"sourceSessionId":"sess-9",
					"selectedRecommendationId":"rec-1",
					"sourceGoal":"Fix parser",
					"appliedRecommendations":[{"kind":"guard","targetId":"rec-1","title":"Check UTF-16"}]
				},
				"dispatchPreflight":{
					"mode":"auto",
					"results":[{"status":"passed","runner":"checks","sourceId":"src-1","summary":"clean"}]
				},
				"readiness":{
					"verdict":"blocked",
					"blockedReasons":["missing-evidence"],
					"warnings":["stale cache"],
					"nextActions":["run tests"],
					"evidence":[{"type":"log","path":".aios/run.log","summary":"captured"}]
				},
				"dispatchEvidence":{"persisted":true,"mode":"live","artifactPath":".aios/dispatch.json","eventId":"ev-1","checkpointId":"cp-1"}
			}`,
			expected: `ORCHESTRATION BLUEPRINT: bugfix
Task: 修复 🚀 surrogate title
Description: Bugfix blueprint

Context: Context with 中文字段 and 🧪

Phases:
- [serial] Implementer: Fix root cause

Learn-Eval Overlay:
- session=sess-9
- selected=rec-1
- goal=Fix parser
- applied recommendations:
  - [guard|rec-1] Check UTF-16

Dispatch Preflight:
- mode=auto actions=1
- [passed] checks source=src-1 clean

Readiness:
- verdict=blocked blockers=missing-evidence
- warning=stale cache
- next actions:
  - run tests
- evidence:
  - [log] .aios/run.log captured

Dispatch Evidence:
- persisted=true
- mode=live
- artifact=.aios/dispatch.json
- event=ev-1
- checkpoint=cp-1

Merge Gate:
- Block on handoff status = blocked|needs-input
- Block when read-only roles report filesTouched
- Block on overlapping file ownership across parallel outputs
- Merge only findings and recommendations when ownership is clean
`,
		},
	}
}

func TestNativeCLIForwardsOriginalDeclaredOptions(t *testing.T) {
	cases := []struct {
		command            string
		args, fields       []string
		fullNormalizedWork bool
		expected           map[string]any
	}{
		{
			command:  "orchestrate",
			args:     []string{"bugfix", "--task", "Fix crash", "--dispatch", "local", "--dry-run", "--format", "json"},
			fields:   []string{"blueprint", "taskTitle", "dispatchMode", "executionMode", "dryRun", "format"},
			expected: map[string]any{"blueprint": "bugfix", "taskTitle": "Fix crash", "dispatchMode": "local", "executionMode": "dry-run", "dryRun": true, "format": "json"},
		},
		{
			command:            "work",
			args:               []string{"Ship", "feature", "--client", "claude-code", "--concurrency", "4", "--session", "sess-1", "--json", "--format", "text", "--dry-run"},
			fullNormalizedWork: true,
			expected: map[string]any{
				"taskTitle": "Ship feature", "contextSummary": "", "clientId": "claude-code", "concurrency": float64(4),
				"serial": false, "dryRun": true, "executionMode": "dry-run", "dispatchMode": "local",
				"blueprint": "feature", "planPath": "", "sessionId": "sess-1", "resumeSessionId": "",
				"retryBlocked": false, "force": false, "preflightMode": "auto", "format": "text", "limit": float64(10),
			},
		},
		{
			command:            "work",
			args:               []string{"--resume", "sess-2", "--serial", "--retry-blocked", "--force", "--limit", "5", "--json"},
			fullNormalizedWork: true,
			expected: map[string]any{
				"taskTitle": "", "contextSummary": "", "clientId": "codex-cli", "concurrency": float64(1),
				"serial": true, "dryRun": false, "executionMode": "live", "dispatchMode": "local",
				"blueprint": "feature", "planPath": "", "sessionId": "", "resumeSessionId": "sess-2",
				"retryBlocked": true, "force": true, "preflightMode": "none", "format": "json", "limit": float64(5),
			},
		},
		{
			command:  "team",
			args:     []string{"4:claude", "--live", "--task", "Parallel review", "--context-budget", "8000"},
			fields:   []string{"concurrency", "clientId", "dispatchMode", "executionMode", "dryRun", "taskTitle", "contextBudgetUnits"},
			expected: map[string]any{"concurrency": float64(4), "clientId": "claude-code", "dispatchMode": "local", "executionMode": "live", "dryRun": false, "taskTitle": "Parallel review", "contextBudgetUnits": float64(8000)},
		},
		{
			command:  "team",
			args:     []string{"--task", "Default team"},
			fields:   []string{"concurrency", "dispatchMode", "executionMode", "format"},
			expected: map[string]any{"concurrency": float64(3), "dispatchMode": "local", "executionMode": "dry-run", "format": "text"},
		},
	}

	for n, c := range cases {
		t.Run(c.command+"-"+j.Num(float64(n)).JSString(), func(t *testing.T) {
			options, help, err := cli.Parse(c.command, c.args)
			if err != nil || help {
				t.Fatal(options, help, err)
			}
			raw, err := text16.Marshal(options)
			if err != nil {
				t.Fatal(err)
			}
			var actual any
			if c.fullNormalizedWork {
				value, err := j.Parse(raw)
				if err != nil {
					t.Fatal(err)
				}
				normalized, err := domain.NormalizeWorkValue(value, j.Obj())
				if err != nil {
					t.Fatal(err)
				}
				raw, err = j.Stringify(normalized, 0)
				if err != nil {
					t.Fatal(err)
				}
				if err = text16.Unmarshal(raw, &actual); err != nil {
					t.Fatal(err)
				}
			} else {
				var value map[string]any
				if err = text16.Unmarshal(raw, &value); err != nil {
					t.Fatal(err)
				}
				selected := map[string]any{}
				for _, field := range c.fields {
					selected[field] = value[field]
				}
				actual = selected
			}
			want := map[string]any{}
			if c.fullNormalizedWork {
				want = c.expected
			} else {
				for _, field := range c.fields {
					want[field] = c.expected[field]
				}
			}
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("declared source flags native=%#v source=%#v", actual, want)
			}
		})
	}
}

func TestPublicWorkExplicitTextFormatOverridesJsonFlag(t *testing.T) {
	expected := noSessionReport
	for _, flags := range [][]string{{"--json", "--format", "text"}, {"--format", "text", "--json"}} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			root := t.TempDir()
			install := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
				t.Setenv(key, root)
			}
			t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
			t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
			var output bytes.Buffer
			args := append([]string{"--task", "Untitled task", "--dry-run"}, flags...)
			if err := cli.Run(context.Background(), "work", args, bytes.NewReader(nil), cli.Config{Workspace: root, Installation: install, Output: &output, Error: io.Discard}); err != nil {
				t.Fatal(err)
			}
			if output.String() != text16.UTF8(expected)+"\n" {
				t.Fatalf("explicit source format was overridden by json boolean\nnative=%q\nsource=%q", output.String(), text16.UTF8(expected)+"\n")
			}
		})
	}
}

func TestPreparedTextReportsMatchOriginalNodeIncludingUTF16(t *testing.T) {
	for _, row := range sourceReports(t) {
		t.Run(row.name, func(t *testing.T) {
			input, err := j.Parse([]byte(row.input))
			if err != nil {
				t.Fatal(err)
			}
			actual, err := reporting.Render(input)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(text16.Units(actual), text16.Units(row.expected)) {
				t.Fatalf("source report mismatch\nnative=%q\nsource=%q", actual, row.expected)
			}
		})
	}
}

func TestDefaultPublicCLITextReportMatchesOriginalStdoutBytes(t *testing.T) {
	expected := noSessionReport
	root := t.TempDir()
	install := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	var output bytes.Buffer
	if err := cli.Run(context.Background(), "orchestrate", nil, bytes.NewReader(nil), cli.Config{Workspace: root, Installation: install, Output: &output, Error: io.Discard}); err != nil {
		t.Fatal(err)
	}
	if output.String() != text16.UTF8(expected)+"\n" {
		t.Fatalf("default stdout mismatch\nnative=%q\nsource=%q", output.String(), text16.UTF8(expected)+"\n")
	}
}
