package orchestration_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type fixtureRegistry struct {
	runtime, provider string
	team              bool
}

func (f fixtureRegistry) FromRuntime(_ context.Context, runtime string) (string, bool, error) {
	if runtime != f.runtime {
		return "", false, nil
	}
	return f.provider, f.team, nil
}

func withoutGeneratedAt(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			if key == "generatedAt" {
				out[key] = "<clock>"
			} else {
				out[key] = withoutGeneratedAt(item)
			}
		}
		return out
	case []any:
		out := []any{}
		for _, item := range v {
			out = append(out, withoutGeneratedAt(item))
		}
		return out
	default:
		return value
	}
}

func TestLearningFullOriginalNodeReportsFromActualCanonicalStores(t *testing.T) {
	const ts = "2026-11-28T00:00:00.000Z"
	meta := func(agent, goal string) string {
		return `{"schemaVersion":1,"sessionId":"synthetic","agent":"` + agent + `","project":"aios","goal":"` + goal + `","status":"active","createdAt":"` + ts + `","updatedAt":"` + ts + `"}`
	}
	emptyHindsight := func(provider string) string {
		p := "null"
		if provider != "" {
			p = `"` + provider + `"`
		}
		return `{"schemaVersion":1,"generatedAt":"<clock>","sessionId":"synthetic","provider":` + p + `,"artifacts":[],"pairsAnalyzed":0,"comparedJobs":0,"resolvedBlockedTurns":0,"repeatedBlockedTurns":0,"regressions":0,"topRepeatedJobs":[],"topRepeatedFailureClasses":[],"lessons":[]}`
	}
	emptyWork := `{"total":0,"blocked":0,"done":0,"blockedRate":0,"byType":[],"failureClasses":[],"retryClasses":[]}`

	cases := []struct {
		name          string
		seed          sessionSeed
		session       string
		agent         string
		provider      string
		limit         int
		teamSupported bool
		expected      string
		wantError     bool
	}{
		{
			name:    "empty-no-checkpoints",
			session: "synthetic",
			seed:    sessionSeed{Meta: meta("codex", "Empty session")},
			limit:   10,
			expected: `{
				"session":{"sessionId":"synthetic","agent":"codex","project":"aios","goal":"Empty session","updatedAt":"` + ts + `"},
				"sample":{"totalCheckpoints":0,"analyzedCheckpoints":0,"telemetryCheckpoints":0,"limit":10},
				"status":{"counts":{"running":0,"blocked":0,"done":0}},
				"signals":{
					"verification":{"counts":{"unknown":0,"passed":0,"failed":0,"partial":0},"knownCount":0,"passRate":0,"unknownRate":0},
					"retry":{"total":0,"average":0,"max":0},"elapsed":{"average":0,"max":0},"failures":{"top":[]},
					"cost":{"inputTokens":0,"outputTokens":0,"totalTokens":0,"usd":0},
					"dispatch":{"runs":0,"successfulRuns":0,"blockedRuns":0,"blockedJobs":0,"hindsight":` + emptyHindsight("") + `,"executorUsage":[],"workItems":` + emptyWork + `,"latestArtifactPath":null,"latestEventId":null}
				},
				"recommendations":{
					"all":[{"kind":"observe","targetType":"sample","targetId":"sample.no-checkpoints","title":"no checkpoints yet","reason":"There are no checkpoints to evaluate for this session.","evidence":"analyzed=0","priority":250}],
					"fix":[],"observe":[{"kind":"observe","targetType":"sample","targetId":"sample.no-checkpoints","title":"no checkpoints yet","reason":"There are no checkpoints to evaluate for this session.","evidence":"analyzed=0","priority":250}],"promote":[]
				}
			}`,
		},
		{
			name:    "telemetry-missing",
			session: "synthetic",
			seed: sessionSeed{
				Meta:        meta("codex", "No telemetry"),
				Checkpoints: `{"seq":1,"ts":"` + ts + `","status":"running","summary":"Working"}` + "\n",
			},
			limit: 10,
			expected: `{
				"session":{"sessionId":"synthetic","agent":"codex","project":"aios","goal":"No telemetry","updatedAt":"` + ts + `"},
				"sample":{"totalCheckpoints":1,"analyzedCheckpoints":1,"telemetryCheckpoints":0,"limit":10},
				"status":{"counts":{"running":1,"blocked":0,"done":0}},
				"signals":{
					"verification":{"counts":{"unknown":1,"passed":0,"failed":0,"partial":0},"knownCount":0,"passRate":0,"unknownRate":1},
					"retry":{"total":0,"average":0,"max":0},"elapsed":{"average":0,"max":0},"failures":{"top":[]},
					"cost":{"inputTokens":0,"outputTokens":0,"totalTokens":0,"usd":0},
					"dispatch":{"runs":0,"successfulRuns":0,"blockedRuns":0,"blockedJobs":0,"hindsight":` + emptyHindsight("") + `,"executorUsage":[],"workItems":` + emptyWork + `,"latestArtifactPath":null,"latestEventId":null}
				},
				"recommendations":{
					"all":[{"kind":"observe","targetType":"sample","targetId":"sample.telemetry-missing","title":"telemetry missing","reason":"Recent checkpoints have no structured telemetry yet.","evidence":"checkpoints=1 telemetry=0","priority":240}],
					"fix":[],"observe":[{"kind":"observe","targetType":"sample","targetId":"sample.telemetry-missing","title":"telemetry missing","reason":"Recent checkpoints have no structured telemetry yet.","evidence":"checkpoints=1 telemetry=0","priority":240}],"promote":[]
				}
			}`,
		},
		{
			name:    "insufficient-sample-unknown-verification",
			session: "synthetic",
			seed: sessionSeed{
				Meta:        meta("codex", "Unknown verification"),
				Checkpoints: `{"seq":1,"ts":"` + ts + `","status":"done","summary":"Done without check","telemetry":{"verification":{"result":"unknown"},"retryCount":0,"elapsedMs":500}}` + "\n",
			},
			limit: 10,
			expected: `{
				"session":{"sessionId":"synthetic","agent":"codex","project":"aios","goal":"Unknown verification","updatedAt":"` + ts + `"},
				"sample":{"totalCheckpoints":1,"analyzedCheckpoints":1,"telemetryCheckpoints":1,"limit":10},
				"status":{"counts":{"running":0,"blocked":0,"done":1}},
				"signals":{
					"verification":{"counts":{"unknown":1,"passed":0,"failed":0,"partial":0},"knownCount":0,"passRate":0,"unknownRate":1},
					"retry":{"total":0,"average":0,"max":0},"elapsed":{"average":500,"max":500},"failures":{"top":[]},
					"cost":{"inputTokens":0,"outputTokens":0,"totalTokens":0,"usd":0},
					"dispatch":{"runs":0,"successfulRuns":0,"blockedRuns":0,"blockedJobs":0,"hindsight":` + emptyHindsight("") + `,"executorUsage":[],"workItems":` + emptyWork + `,"latestArtifactPath":null,"latestEventId":null}
				},
				"recommendations":{
					"all":[
						{"kind":"fix","targetType":"gate","targetId":"gate.verification-results","title":"wire real verification results","reason":"Most checkpoints are still unknown, so learn-eval cannot trust the outcome signal yet.","evidence":"unknown=1/1","priority":350,"nextCommand":"aios quality-gate full"},
						{"kind":"observe","targetType":"sample","targetId":"sample.insufficient-sample","title":"insufficient sample","reason":"Keep collecting telemetry before promoting this workflow.","evidence":"telemetry=1","priority":230}
					],
					"fix":[{"kind":"fix","targetType":"gate","targetId":"gate.verification-results","title":"wire real verification results","reason":"Most checkpoints are still unknown, so learn-eval cannot trust the outcome signal yet.","evidence":"unknown=1/1","priority":350,"nextCommand":"aios quality-gate full"}],
					"observe":[{"kind":"observe","targetType":"sample","targetId":"sample.insufficient-sample","title":"insufficient sample","reason":"Keep collecting telemetry before promoting this workflow.","evidence":"telemetry=1","priority":230}],
					"promote":[]
				}
			}`,
		},
		{
			name:    "auth-retries-cost",
			session: "synthetic",
			seed:    authRetriesCostSessionSeed(),
			limit:   10,
			expected: `{
				"session":{"sessionId":"synthetic","agent":"codex","project":"aios","goal":"Stabilize auth retry flow","updatedAt":"2026-11-28T00:05:00.000Z"},
				"sample":{"totalCheckpoints":2,"analyzedCheckpoints":2,"telemetryCheckpoints":2,"limit":10},
				"status":{"counts":{"running":0,"blocked":2,"done":0}},
				"signals":{
					"verification":{"counts":{"unknown":0,"passed":0,"failed":2,"partial":0},"knownCount":2,"passRate":0,"unknownRate":0},
					"retry":{"total":5,"average":2.5,"max":3},"elapsed":{"average":4000,"max":4500},"failures":{"top":[{"category":"auth","count":2}]},
					"cost":{"inputTokens":2000,"outputTokens":700,"totalTokens":2700,"usd":0.021},
					"dispatch":{"runs":0,"successfulRuns":0,"blockedRuns":0,"blockedJobs":0,"hindsight":` + emptyHindsight("") + `,"executorUsage":[],"workItems":` + emptyWork + `,"latestArtifactPath":null,"latestEventId":null}
				},
				"recommendations":{
					"all":[
						{"kind":"fix","targetType":"gate","targetId":"gate.auth-preflight","title":"auth preflight gate","reason":"Auth-related failures are recurring; add a reusable login/session-validity check before execution.","evidence":"auth=2","priority":340,"nextCommand":"aios quality-gate pre-pr"},
						{"kind":"fix","targetType":"runbook","targetId":"runbook.retry-budget-policy","title":"retry budget policy","reason":"Retries are trending high; add retry limits and a standard escalation path.","evidence":"avg=2.5 max=3","priority":320,"nextCommand":"aios doctor"},
						{"kind":"observe","targetType":"sample","targetId":"sample.insufficient-sample","title":"insufficient sample","reason":"Keep collecting telemetry before promoting this workflow.","evidence":"telemetry=2","priority":230}
					],
					"fix":[
						{"kind":"fix","targetType":"gate","targetId":"gate.auth-preflight","title":"auth preflight gate","reason":"Auth-related failures are recurring; add a reusable login/session-validity check before execution.","evidence":"auth=2","priority":340,"nextCommand":"aios quality-gate pre-pr"},
						{"kind":"fix","targetType":"runbook","targetId":"runbook.retry-budget-policy","title":"retry budget policy","reason":"Retries are trending high; add retry limits and a standard escalation path.","evidence":"avg=2.5 max=3","priority":320,"nextCommand":"aios doctor"}
					],
					"observe":[{"kind":"observe","targetType":"sample","targetId":"sample.insufficient-sample","title":"insufficient sample","reason":"Keep collecting telemetry before promoting this workflow.","evidence":"telemetry=2","priority":230}],
					"promote":[]
				}
			}`,
		},
		{
			name:    "blocked-without-failure-category",
			session: "synthetic",
			seed: sessionSeed{
				Meta: meta("codex", "Blocked triage"),
				Checkpoints: "" +
					`{"seq":1,"ts":"` + ts + `","status":"done","telemetry":{"verification":{"result":"passed"},"retryCount":0,"elapsedMs":1000}}` + "\n" +
					`{"seq":2,"ts":"` + ts + `","status":"done","telemetry":{"verification":{"result":"passed"},"retryCount":0,"elapsedMs":1000}}` + "\n" +
					`{"seq":3,"ts":"` + ts + `","status":"blocked","telemetry":{"verification":{"result":"passed"},"retryCount":0,"elapsedMs":1000}}` + "\n",
			},
			limit: 10,
			expected: `{
				"session":{"sessionId":"synthetic","agent":"codex","project":"aios","goal":"Blocked triage","updatedAt":"` + ts + `"},
				"sample":{"totalCheckpoints":3,"analyzedCheckpoints":3,"telemetryCheckpoints":3,"limit":10},
				"status":{"counts":{"running":0,"blocked":1,"done":2}},
				"signals":{
					"verification":{"counts":{"unknown":0,"passed":3,"failed":0,"partial":0},"knownCount":3,"passRate":1,"unknownRate":0},
					"retry":{"total":0,"average":0,"max":0},"elapsed":{"average":1000,"max":1000},"failures":{"top":[]},
					"cost":{"inputTokens":0,"outputTokens":0,"totalTokens":0,"usd":0},
					"dispatch":{"runs":0,"successfulRuns":0,"blockedRuns":0,"blockedJobs":0,"hindsight":` + emptyHindsight("") + `,"executorUsage":[],"workItems":` + emptyWork + `,"latestArtifactPath":null,"latestEventId":null}
				},
				"recommendations":{
					"all":[{"kind":"fix","targetType":"gate","targetId":"gate.blocked-triage","title":"blocked-path triage gate","reason":"Blocked checkpoints exist without a clear dominant failure category; add a preflight gate or runbook.","evidence":"blocked=1","priority":330,"nextCommand":"aios quality-gate pre-pr"}],
					"fix":[{"kind":"fix","targetType":"gate","targetId":"gate.blocked-triage","title":"blocked-path triage gate","reason":"Blocked checkpoints exist without a clear dominant failure category; add a preflight gate or runbook.","evidence":"blocked=1","priority":330,"nextCommand":"aios quality-gate pre-pr"}],
					"observe":[],"promote":[]
				}
			}`,
		},
		{
			name:          "merge-gate-blocked-dispatch",
			session:       "synthetic",
			seed:          retryBlockedSessionSeed(),
			agent:         "claude-code",
			provider:      "claude",
			teamSupported: true,
			limit:         10,
			expected: `{
				"session":{"sessionId":"synthetic","agent":"claude-code","project":"aios","goal":"Retry blocked feature","updatedAt":"` + ts + `"},
				"sample":{"totalCheckpoints":1,"analyzedCheckpoints":1,"telemetryCheckpoints":1,"limit":10},
				"status":{"counts":{"running":0,"blocked":1,"done":0}},
				"signals":{
					"verification":{"counts":{"unknown":0,"passed":0,"failed":1,"partial":0},"knownCount":1,"passRate":0,"unknownRate":0},
					"retry":{"total":1,"average":1,"max":1},"elapsed":{"average":1200,"max":1200},"failures":{"top":[{"category":"merge-gate-blocked","count":1}]},
					"cost":{"inputTokens":0,"outputTokens":0,"totalTokens":0,"usd":0},
					"dispatch":{
						"runs":1,"successfulRuns":0,"blockedRuns":1,"blockedJobs":1,
						"hindsight":{"schemaVersion":1,"generatedAt":"<clock>","sessionId":"synthetic","provider":"claude","artifacts":[{"artifactPath":".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json","ts":"` + ts + `"}],"pairsAnalyzed":0,"comparedJobs":0,"resolvedBlockedTurns":0,"repeatedBlockedTurns":0,"regressions":0,"topRepeatedJobs":[],"topRepeatedFailureClasses":[],"lessons":[]},
						"executorUsage":[{"executor":"local-merge-gate","count":1},{"executor":"local-phase","count":1}],
						"workItems":` + emptyWork + `,
						"latestArtifactPath":".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json",
						"latestEventId":"synthetic#1"
					}
				},
				"recommendations":{
					"all":[
						{"kind":"fix","targetType":"runbook","targetId":"runbook.dispatch-merge-triage","title":"dispatch merge triage runbook","reason":"Dry-run orchestration is blocking at the merge gate; resolve ownership or blocked handoff issues before enabling a real runtime.","evidence":"merge-gate-blocked=1 blockedRuns=1 blockedJobs=1","priority":345,"nextCommand":"aios orchestrate --session synthetic --dispatch local --execute dry-run --format json","nextArtifact":".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"},
						{"kind":"observe","targetType":"sample","targetId":"sample.insufficient-sample","title":"insufficient sample","reason":"Keep collecting telemetry before promoting this workflow.","evidence":"telemetry=1","priority":230}
					],
					"fix":[{"kind":"fix","targetType":"runbook","targetId":"runbook.dispatch-merge-triage","title":"dispatch merge triage runbook","reason":"Dry-run orchestration is blocking at the merge gate; resolve ownership or blocked handoff issues before enabling a real runtime.","evidence":"merge-gate-blocked=1 blockedRuns=1 blockedJobs=1","priority":345,"nextCommand":"aios orchestrate --session synthetic --dispatch local --execute dry-run --format json","nextArtifact":".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"}],
					"observe":[{"kind":"observe","targetType":"sample","targetId":"sample.insufficient-sample","title":"insufficient sample","reason":"Keep collecting telemetry before promoting this workflow.","evidence":"telemetry=1","priority":230}],
					"promote":[]
				}
			}`,
		},
		{
			name:          "promote-stable-slow-dispatch",
			session:       "synthetic",
			agent:         "claude-code",
			provider:      "claude",
			teamSupported: true,
			limit:         10,
			seed: sessionSeed{
				Meta: meta("claude-code", "Ship stable feature"),
				Checkpoints: "" +
					`{"seq":1,"ts":"` + ts + `","status":"done","artifacts":[".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"],"telemetry":{"verification":{"result":"passed"},"retryCount":0,"elapsedMs":120000}}` + "\n" +
					`{"seq":2,"ts":"` + ts + `","status":"done","telemetry":{"verification":{"result":"passed"},"retryCount":1,"elapsedMs":130000}}` + "\n" +
					`{"seq":3,"ts":"` + ts + `","status":"done","telemetry":{"verification":{"result":"passed"},"retryCount":0,"elapsedMs":110000}}` + "\n",
				Events: `{"seq":1,"ts":"` + ts + `","role":"assistant","kind":"orchestration.dispatch-run","text":"ok","refs":[".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"]}` + "\n",
				Artifacts: map[string]string{
					"dispatch-run-2026-11-28T00-00-00-000Z.json": `{"schemaVersion":1,"persistedAt":"` + ts + `","dispatchRun":{"ok":true,"mode":"dry-run","executorRegistry":["local-phase"],"jobRuns":[{"jobId":"phase.plan","status":"completed"}],"finalOutputs":[{"jobId":"phase.plan"}]},"workItemTelemetry":{"items":[{"itemId":"phase.plan","itemType":"phase","status":"done","failureClass":"none","retryClass":"none"}]}}`,
				},
			},
			expected: `{
				"session":{"sessionId":"synthetic","agent":"claude-code","project":"aios","goal":"Ship stable feature","updatedAt":"` + ts + `"},
				"sample":{"totalCheckpoints":3,"analyzedCheckpoints":3,"telemetryCheckpoints":3,"limit":10},
				"status":{"counts":{"running":0,"blocked":0,"done":3}},
				"signals":{
					"verification":{"counts":{"unknown":0,"passed":3,"failed":0,"partial":0},"knownCount":3,"passRate":1,"unknownRate":0},
					"retry":{"total":1,"average":0.33,"max":1},"elapsed":{"average":120000,"max":130000},"failures":{"top":[]},
					"cost":{"inputTokens":0,"outputTokens":0,"totalTokens":0,"usd":0},
					"dispatch":{
						"runs":1,"successfulRuns":1,"blockedRuns":0,"blockedJobs":0,
						"hindsight":{"schemaVersion":1,"generatedAt":"<clock>","sessionId":"synthetic","provider":"claude","artifacts":[{"artifactPath":".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json","ts":"` + ts + `"}],"pairsAnalyzed":0,"comparedJobs":0,"resolvedBlockedTurns":0,"repeatedBlockedTurns":0,"regressions":0,"topRepeatedJobs":[],"topRepeatedFailureClasses":[],"lessons":[]},
						"executorUsage":[{"executor":"local-phase","count":1}],
						"workItems":{"total":1,"blocked":0,"done":1,"blockedRate":0,"byType":[{"itemType":"phase","total":1,"blocked":0,"blockedRate":0}],"failureClasses":[],"retryClasses":[]},
						"latestArtifactPath":".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json",
						"latestEventId":"synthetic#1"
					}
				},
				"recommendations":{
					"all":[
						{"kind":"observe","targetType":"sample","targetId":"sample.latency-watch","title":"slow-path watch","reason":"The workflow is succeeding but remains slow; keep tracking elapsed time before tightening budgets.","evidence":"avgElapsedMs=120000","priority":220},
						{"kind":"observe","targetType":"sample","targetId":"sample.dispatch-evidence-present","title":"dispatch evidence present","reason":"Dry-run orchestration evidence is flowing into ContextDB; keep collecting runs before enabling a real runtime.","evidence":"runs=1 executors=local-phase=1","priority":215,"nextArtifact":".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"},
						{"kind":"promote","targetType":"blueprint","targetId":"blueprint.feature","title":"promote workflow blueprint","reason":"This flow is stable enough to capture as a reusable subagent blueprint.","evidence":"passRate=1 retries=0.33","priority":120,"nextCommand":"aios orchestrate feature --task \"Ship stable feature\" --context \"learn-eval promotion candidate for feature; passRate=1; retries=0.33\""},
						{"kind":"promote","targetType":"checklist","targetId":"checklist.verification-standard","title":"promote verification checklist","reason":"Verification is consistent enough to standardize into a reusable quality gate checklist.","evidence":"known=3 passed=3","priority":110,"nextCommand":"aios quality-gate pre-pr"}
					],
					"fix":[],
					"observe":[
						{"kind":"observe","targetType":"sample","targetId":"sample.latency-watch","title":"slow-path watch","reason":"The workflow is succeeding but remains slow; keep tracking elapsed time before tightening budgets.","evidence":"avgElapsedMs=120000","priority":220},
						{"kind":"observe","targetType":"sample","targetId":"sample.dispatch-evidence-present","title":"dispatch evidence present","reason":"Dry-run orchestration evidence is flowing into ContextDB; keep collecting runs before enabling a real runtime.","evidence":"runs=1 executors=local-phase=1","priority":215,"nextArtifact":".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"}
					],
					"promote":[
						{"kind":"promote","targetType":"blueprint","targetId":"blueprint.feature","title":"promote workflow blueprint","reason":"This flow is stable enough to capture as a reusable subagent blueprint.","evidence":"passRate=1 retries=0.33","priority":120,"nextCommand":"aios orchestrate feature --task \"Ship stable feature\" --context \"learn-eval promotion candidate for feature; passRate=1; retries=0.33\""},
						{"kind":"promote","targetType":"checklist","targetId":"checklist.verification-standard","title":"promote verification checklist","reason":"Verification is consistent enough to standardize into a reusable quality gate checklist.","evidence":"known=3 passed=3","priority":110,"nextCommand":"aios quality-gate pre-pr"}
					]
				}
			}`,
		},
		{
			name:      "malformed-jsonl",
			session:   "synthetic",
			seed:      sessionSeed{Meta: meta("codex", "Malformed"), Checkpoints: "{not-valid-json\n"},
			limit:     10,
			wantError: true,
		},
	}
	if len(cases) != 8 {
		t.Fatal("eight original source cases required")
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			seedSession(t, root, c.session, c.seed)
			data, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "HOME": root, "USERPROFILE": root}})
			if err != nil {
				t.Fatal(err)
			}
			defer data.Close()
			actual, err := learning.Build(context.Background(), data, c.session, c.limit, time.UnixMilli(1700000000000), fixtureRegistry{runtime: c.agent, provider: c.provider, team: c.teamSupported})
			if c.wantError {
				if err == nil {
					t.Fatal("original source rejected malformed JSONL but native silently accepted it")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := p.Stringify(actual, 0)
			if err != nil {
				t.Fatal(err)
			}
			var got, want any
			if err = json.Unmarshal(encoded, &got); err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal([]byte(c.expected), &want); err != nil {
				t.Fatal(err)
			}
			got, want = withoutGeneratedAt(got), withoutGeneratedAt(want)
			if !reflect.DeepEqual(got, want) {
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				wantJSON, _ := json.MarshalIndent(want, "", "  ")
				t.Fatalf("complete original source report mismatch\nnative=%s\nsource=%s", gotJSON, wantJSON)
			}
		})
	}
}
