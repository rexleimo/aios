package reporting_test

import (
	"bytes"
	"context"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/hud"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestOriginalHUDRenderAllPresetsAndWatchMetadataThroughPublicSDK(t *testing.T) {
	richState := `{
		"selection":{"sessionId":"sess-1","provider":"codex","agent":"codex-cli"},
		"session":{"status":"running","updatedAt":"2026-04-01T10:00:00.000Z","goal":"Verify HUD presets"},
		"latestCheckpoint":{
			"seq":4,
			"status":"running",
			"summary":"Running pure Go suite",
			"telemetry":{"verification":{"result":"passed"},"retryCount":1,"elapsedMs":1200,"cost":{"totalTokens":500,"usd":0.0125}}
		},
		"latestHarnessRun":{"status":"running","iterationCount":2,"lastOutcome":"retry-needed","lastFailureClass":"timeout","backoff":{"nextDelayMs":500},"worktree":{"enabled":true,"preserved":true}},
		"harnessControl":{"stopRequested":false},
		"latestDispatch":{
			"ok":false,
			"mode":"live",
			"jobCount":3,
			"blockedJobs":1,
			"executors":["codex","claude"],
			"artifactPath":".aios/dispatch.json",
			"dispatchInsights":{"status":"attention","score":65,"signals":[{"id":"sig-1","severity":"high","count":2}],"suggestedActions":[{"id":"act-retry"}]},
			"jobProgress":{"total":3,"done":1,"running":1,"blocked":1,"queued":0},
			"toolProgress":[
				{"tool":"codex","total":2,"done":1,"running":1,"blocked":0,"queued":0},
				{"tool":"claude","total":1,"done":0,"running":0,"blocked":1,"queued":0}
			],
			"workItems":{"total":3,"queued":0,"running":1,"blocked":1,"done":1},
			"blocked":[{"jobId":"job-2","role":"reviewer","jobType":"verify","workItemRefs":["wi-2"],"attempts":2,"failureClass":"timeout","retryClass":"retryable","turnId":"turn-9","error":"deadline exceeded"}]
		},
		"latestQualityGate":{"outcome":"retry-needed","categoryRef":"category:lint","failureCategory":"lint"},
		"dispatchHindsight":{
			"pairsAnalyzed":2,
			"comparedJobs":3,
			"repeatedBlockedTurns":1,
			"regressions":0,
			"resolvedBlockedTurns":1,
			"topRepeatedFailureClasses":[{"failureClass":"timeout","count":2}],
			"topRepeatedJobs":[{"jobId":"job-2","count":2}],
			"lessons":[{"kind":"repeat-blocked","jobId":"job-2","from":{"failureClass":"timeout"},"workItemRefs":["wi-2"],"hint":"Increase timeout"}]
		},
		"dispatchFixHint":{"targetId":"fix-timeout","title":"Raise timeout","evidence":"2 timeouts","nextCommand":"aios team retry"},
		"latestSkillCandidate":{"skillId":"go-tests","scope":"repo","failureClass":"timeout","lessonCount":2,"reviewMode":"draft","reviewStatus":"pending","patchHint":"Keep tests hermetic"},
		"watchdog":{"decision":"warn","readiness":{"verdict":"degraded"}},
		"warnings":["slow worker"],
		"harnessSuggestedCommands":["aios harness status"],
		"suggestedCommands":["aios team status"]
	}`

	watchMeta := `{
		"renderIntervalMs":250,
		"dataRefreshMs":1000,
		"renderIntervalLabel":"auto(250-2000ms)",
		"dataRefreshLabel":"1000ms",
		"fast":true,
		"dataAgeMs":2000,
		"stalled":true,
		"stalledForMs":35000,
		"stalledThresholdMs":30000,
		"stalledToolSummary":"claude:0/1(r=0 b=1 q=0)"
	}`

	cases := []struct {
		name     string
		inputs   string
		expected string
	}{
		{
			name:   "minimal-preset-with-watch-meta",
			inputs: `{"state":` + richState + `,"options":{"preset":"minimal","watchMeta":` + watchMeta + `}}`,
			expected: "session=sess-1 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T10:00:00.000Z\n" +
				"Harness: status=running iteration=2 outcome=retry-needed fail=timeout backoff=500ms stopRequested=false worktree=preserved dispatch=blocked(1) insights=attention(65) jobs=1/3 run=1 blk=1 tool=codex:1/2 +1 quality=failed(category:lint) skill=go-tests/timeout#2 readiness=degraded\n" +
				"watch: render=auto(250-2000ms) data-refresh=1000ms fast=on data-age=2000ms stalled=on(35000ms>=30000ms tools=claude:0/1(r=0 b=1 q=0))\n",
		},
		{
			name:   "focused-preset-default-fallback",
			inputs: `{"state":` + richState + `,"options":{"preset":"unknown","watchMeta":` + watchMeta + `}}`,
			expected: "AIOS HUD (focused)\n" +
				"session=sess-1 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T10:00:00.000Z\n" +
				"watch: render=auto(250-2000ms) data-refresh=1000ms fast=on data-age=2000ms stalled=on(35000ms>=30000ms tools=claude:0/1(r=0 b=1 q=0))\n" +
				"\n" +
				"Goal: Verify HUD presets\n" +
				"Checkpoint: #4 running [verify=passed retries=1 elapsedMs=1200 cost(tokens=500 usd=0.0125)] - Running pure Go suite\n" +
				"Harness: status=running iteration=2 outcome=retry-needed fail=timeout backoff=500ms stopRequested=false worktree=preserved\n" +
				"Dispatch: blocked mode=live jobs=3 blocked=1 executors=codex,claude artifact=.aios/dispatch.json\n" +
				"Dispatch Insights: status=attention score=65 signals=sig-1:high#2 actions=act-retry\n" +
				"Watchdog: decision=warn readiness=degraded\n" +
				"Dispatch Progress: jobs total=3 done=1 running=1 blocked=1 queued=0 completion=33%\n" +
				"Tool Progress: codex 1/2 (r=1 b=0 q=0) | claude 0/1 (r=0 b=1 q=0)\n" +
				"Quality: failed (lint)\n" +
				"Dispatch Hindsight: pairs=2 comparedJobs=3 repeatBlocked=1 regressions=0 resolved=1 topFailures=timeout=2 topJobs=job-2=2\n" +
				"FixHint: [fix-timeout] Raise timeout (2 timeouts) Next: aios team retry\n" +
				"SkillCandidate: skill=go-tests scope=repo failure=timeout lessons=2 review=draft status=pending hint=\"Keep tests hermetic\"\n" +
				"WorkItems: total=3 queued=0 running=1 blocked=1 done=1\n" +
				"\n" +
				"Warnings:\n" +
				"- slow worker\n" +
				"\n" +
				"Next:\n" +
				"- aios harness status\n" +
				"- aios team status\n",
		},
		{
			name:   "full-preset-includes-blocked-jobs-and-lessons",
			inputs: `{"state":` + richState + `,"options":{"preset":"full"}}`,
			expected: "AIOS HUD (full)\n" +
				"session=sess-1 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T10:00:00.000Z\n" +
				"\n" +
				"Goal: Verify HUD presets\n" +
				"Checkpoint: #4 running [verify=passed retries=1 elapsedMs=1200 cost(tokens=500 usd=0.0125)] - Running pure Go suite\n" +
				"Harness: status=running iteration=2 outcome=retry-needed fail=timeout backoff=500ms stopRequested=false worktree=preserved\n" +
				"Dispatch: blocked mode=live jobs=3 blocked=1 executors=codex,claude artifact=.aios/dispatch.json\n" +
				"Dispatch Insights: status=attention score=65 signals=sig-1:high#2 actions=act-retry\n" +
				"Watchdog: decision=warn readiness=degraded\n" +
				"Dispatch Progress: jobs total=3 done=1 running=1 blocked=1 queued=0 completion=33%\n" +
				"Tool Progress: codex 1/2 (r=1 b=0 q=0) | claude 0/1 (r=0 b=1 q=0)\n" +
				"Quality: failed (lint)\n" +
				"Dispatch Hindsight: pairs=2 comparedJobs=3 repeatBlocked=1 regressions=0 resolved=1 topFailures=timeout=2 topJobs=job-2=2\n" +
				"FixHint: [fix-timeout] Raise timeout (2 timeouts) Next: aios team retry\n" +
				"SkillCandidate: skill=go-tests scope=repo failure=timeout lessons=2 review=draft status=pending hint=\"Keep tests hermetic\"\n" +
				"WorkItems: total=3 queued=0 running=1 blocked=1 done=1\n" +
				"\n" +
				"Blocked jobs:\n" +
				"- job-2 (reviewer/verify wi=wi-2 a=2 fail=timeout retry=retryable) turn=turn-9: deadline exceeded\n" +
				"\n" +
				"Hindsight lessons:\n" +
				"- repeat-blocked job=job-2 fail=timeout wi=wi-2: Increase timeout\n" +
				"\n" +
				"Warnings:\n" +
				"- slow worker\n" +
				"\n" +
				"Next:\n" +
				"- aios harness status\n" +
				"- aios team status\n",
		},
		{
			name:   "empty-state-focused",
			inputs: `{"state":{},"options":{"preset":"focused"}}`,
			expected: "AIOS HUD (focused)\n" +
				"(no session selected)\n" +
				"\n" +
				"Goal: (none)\n" +
				"Checkpoint: (none)\n" +
				"\n" +
				"Dispatch: (none)\n",
		},
		{
			name:   "minimal-preset-blocked-zero-jobs",
			inputs: `{"state":{"selection":{"sessionId":"sess-zero"},"latestDispatch":{"ok":false,"blockedJobs":0}},"options":{"preset":"minimal"}}`,
			expected: "session=sess-zero\n" +
				"dispatch=blocked(0)\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request, _ := p.Stringify(p.Obj(
				p.Field("schemaVersion", p.Num(1)),
				p.Field("op", p.Str("team-hud-render")),
				p.Field("inputs", mustJSON(t, tc.inputs)),
			), 0)
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{}); err != nil {
				t.Fatal(err)
			}
			result, err := p.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			if result.Kind != p.StringKind || result.Text != tc.expected {
				t.Fatalf("original HUD renderer bytes changed\nnative=%q\nsource=%q", result.Text, tc.expected)
			}
		})
	}
}

func TestHUDMinimalBlockedZeroRendersZeroCount(t *testing.T) {
	options := mustJSON(t, `{"preset":"minimal"}`)
	for _, tc := range []struct {
		name  string
		state string
		want  string
	}{
		{
			name:  "explicit-zero-blocked-jobs",
			state: `{"selection":{"sessionId":"sess-zero"},"latestDispatch":{"ok":false,"blockedJobs":0}}`,
			want:  "session=sess-zero\ndispatch=blocked(0)\n",
		},
		{
			name:  "missing-blocked-jobs-defaults-to-zero",
			state: `{"selection":{"sessionId":"sess-missing"},"latestDispatch":{"ok":false}}`,
			want:  "session=sess-missing\ndispatch=blocked(0)\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := hud.Render(mustJSON(t, tc.state), options)
			if got != tc.want {
				t.Fatalf("hud.Render minimal blocked(0) mismatch\ngot=%q\nwant=%q", got, tc.want)
			}
		})
	}
}
