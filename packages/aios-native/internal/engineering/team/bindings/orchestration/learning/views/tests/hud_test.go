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
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestHUDCanonicalReadMatchesOriginalStateThroughPublicSDK(t *testing.T) {
	registry := defaultRegistry()
	const nowISO = "2026-04-01T12:00:00.000Z"

	dispatchJSON := `{"persistedAt":"2026-04-01T11:58:00.000Z","dispatchRun":{"ok":false,"mode":"dry-run","executorRegistry":["local-dry-run"],"jobRuns":[{"jobId":"job-1","jobType":"implement","role":"builder","status":"blocked","workItemRefs":["wi-1"],"turn":{"outcome":"blocked","error":"lint failed","nextStateRefs":["category:lint"]}}],"finalOutputs":[]},"dispatchPlan":{"mode":"dry-run","jobs":[{"jobId":"job-1","jobType":"implement","role":"builder"}]},"workItemTelemetry":{"items":[]}}`
	candidateJSON := `{"kind":"learn-eval.skill-candidate","persistedAt":"2026-04-01T11:57:00.000Z","generatedAt":"2026-04-01T11:57:00.000Z","candidate":{"skillId":"fixture-skill","scope":"repo","patchHint":"Run lint before commit"},"lessonCluster":{"failureClass":"lint-error","kind":"repeated","count":2},"evidence":{"sourceArtifactPath":".aios/context-db/sessions/s-09/artifacts/dispatch-run-20260401T115800Z.json"},"review":{"mode":"manual","status":"candidate","sourceDraftTargetId":"draft-9"}}`
	qualityEvent := `{"id":"ev-1","seq":1,"ts":"2026-04-01T11:58:30.000Z","kind":"verification.quality-gate","turn":{"turnId":"t-1","outcome":"failed","environment":"local","nextStateRefs":["category:lint"]}}`
	checkpointLine := `{"seq":1,"status":"blocked","summary":"Blocked on lint","nextActions":["Fix lint"]}`
	harnessSummary := `{"schemaVersion":1,"sessionId":"s-09","status":"running","updatedAt":"2026-04-01T11:59:00.000Z","iterationCount":2,"lastIteration":2,"lastOutcome":"blocked","lastFailureClass":"lint-error"}`
	harnessControl := `{"schemaVersion":1,"sessionId":"s-09","stopRequested":false,"updatedAt":"2026-04-01T11:59:00.000Z"}`

	fullSessionFiles := map[string]string{
		".aios/context-db/sessions/s-09/meta.json":                                       `{"sessionId":"s-09","agent":"codex-cli","status":"running","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"}`,
		".aios/context-db/sessions/s-09/state.json":                                      `{"phase":"implement","active":true}`,
		".aios/context-db/sessions/s-09/l1-checkpoints.jsonl":                            checkpointLine + "\n",
		".aios/context-db/sessions/s-09/l2-events.jsonl":                                 qualityEvent + "\n",
		".aios/context-db/sessions/s-09/artifacts/dispatch-run-20260401T115800Z.json":    dispatchJSON,
		".aios/context-db/sessions/s-09/artifacts/skill-candidate-20260401T115700Z.json": candidateJSON,
		".aios/context-db/sessions/s-09/artifacts/solo-harness/run-summary.json":         harnessSummary,
		".aios/context-db/sessions/s-09/artifacts/solo-harness/control.json":             harnessControl,
	}

	expectedDispatch := `{"artifactPath":".aios/context-db/sessions/s-09/artifacts/dispatch-run-20260401T115800Z.json","persistedAt":"2026-04-01T11:58:00.000Z","ok":false,"mode":"dry-run","jobCount":1,"blockedJobs":1,"blockedJobIds":["job-1"],"blocked":[{"jobId":"job-1","jobType":"implement","role":"builder","turnId":"","workItemRefs":["wi-1"],"attempts":0,"failureClass":"","retryClass":"","error":""}],"executors":["local-dry-run"],"finalOutputs":0,"workItems":null,"jobProgress":{"total":1,"queued":0,"running":0,"blocked":1,"done":0,"completionRatio":0},"toolProgress":[{"tool":"local-dry-run","total":1,"queued":0,"running":0,"blocked":1,"done":0,"completionRatio":0}],"dispatchInsights":null,"raw":` + dispatchJSON + `,"provider":"codex"}`
	expectedCandidate := `{"artifactPath":".aios/context-db/sessions/s-09/artifacts/skill-candidate-20260401T115700Z.json","persistedAt":"2026-04-01T11:57:00.000Z","generatedAt":"2026-04-01T11:57:00.000Z","kind":"learn-eval.skill-candidate","skillId":"fixture-skill","scope":"repo","failureClass":"lint-error","lessonKind":"repeated","lessonCount":2,"patchHint":"Run lint before commit","sourceArtifactPath":".aios/context-db/sessions/s-09/artifacts/dispatch-run-20260401T115800Z.json","sourceDraftTargetId":"draft-9","reviewStatus":"candidate","reviewMode":"manual","raw":` + candidateJSON + `,"parseError":""}`
	expectedQuality := `{"kind":"verification.quality-gate","eventId":"ev-1","seq":1,"ts":"2026-04-01T11:58:30.000Z","turnId":"t-1","outcome":"failed","environment":"local","nextStateRefs":["category:lint"],"categoryRef":"category:lint","failureCategory":"lint"}`
	expectedControl := `{"schemaVersion":1,"kind":"solo-harness.control","sessionId":"s-09","stopRequested":false,"reason":"","requestedAt":null,"updatedAt":"2026-04-01T11:59:00.000Z"}`

	expectedHarness := `{"schemaVersion":1,"kind":"solo-harness.run-summary","sessionId":"s-09","objective":"","status":"running","provider":"codex","clientId":"codex-cli","profile":"standard","aiosRootDir":"","workspaceRoot":"","iterationCount":2,"lastIteration":2,"lastOutcome":"blocked","lastFailureClass":"lint-error","lastStage":"","latestEvidence":[],"stopRequested":false,"backoff":{"consecutiveInfraFailures":0,"nextDelayMs":0,"until":null},"pacing":null,"worktree":{"enabled":false,"baseRef":"HEAD","path":"","workspacePath":"","initialHead":"","preserved":false,"cleanupReason":""},"continuity":{"markdownPath":"","jsonPath":""},"createdAt":"2026-04-01T12:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"}`
	expectedHindsight := `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","sessionId":"s-09","provider":"codex","artifacts":[{"artifactPath":".aios/context-db/sessions/s-09/artifacts/dispatch-run-20260401T115800Z.json","ts":""}],"pairsAnalyzed":0,"comparedJobs":0,"resolvedBlockedTurns":0,"repeatedBlockedTurns":0,"regressions":0,"topRepeatedJobs":[],"topRepeatedFailureClasses":[],"lessons":[]}`

	cases := []struct {
		name                  string
		files                 map[string]string
		options               string
		expected              string
		legacyJournalMigrated bool
	}{
		{
			name:     "empty-repo-no-sessions",
			files:    map[string]string{},
			options:  `{"provider":"codex"}`,
			expected: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","selection":{"sessionId":"","provider":"codex","agent":"codex-cli","source":"none"},"session":null,"sessionState":null,"latestCheckpoint":null,"latestDispatch":null,"latestHarnessRun":null,"harnessControl":null,"harnessSuggestedCommands":[],"latestSkillCandidate":null,"recentSkillCandidates":[],"latestQualityGate":null,"suggestedCommands":[],"warnings":["No ContextDB sessions found in this repo."]}`,
		},
		{
			name:                  "full-session-with-legacy-journal-migration",
			files:                 fullSessionFiles,
			options:               `{"provider":"codex","skillCandidateLimit":1}`,
			legacyJournalMigrated: true,
			expected:              `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","selection":{"sessionId":"s-09","provider":"codex","agent":"codex-cli","source":"provider-latest"},"session":{"sessionId":"s-09","agent":"codex-cli","status":"running","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"},"sessionState":{"phase":"implement","active":true},"latestCheckpoint":{"seq":1,"status":"blocked","summary":"Blocked on lint","nextActions":["Fix lint"]},"latestDispatch":` + expectedDispatch + `,"latestHarnessRun":` + expectedHarness + `,"harnessControl":` + expectedControl + `,"harnessSuggestedCommands":["aios harness status --session s-09 --json","aios harness resume --session s-09","aios harness stop --session s-09"],"latestSkillCandidate":` + expectedCandidate + `,"recentSkillCandidates":[` + expectedCandidate + `],"latestQualityGate":` + expectedQuality + `,"dispatchHindsight":` + expectedHindsight + `,"dispatchFixHint":null,"suggestedCommands":["aios orchestrate --session s-09 --dispatch local --execute dry-run","aios learn-eval --session s-09","aios team --resume s-09 --retry-blocked --provider codex --workers 2 --dry-run","aios learn-eval --session s-09 --apply-draft draft-9 --apply-dry-run"],"warnings":[]}`,
		},
		{
			name:     "fast-mode-skips-state-checkpoint-and-suggested-commands",
			files:    fullSessionFiles,
			options:  `{"provider":"codex","fast":true}`,
			expected: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","selection":{"sessionId":"s-09","provider":"codex","agent":"codex-cli","source":"provider-latest"},"session":{"sessionId":"s-09","agent":"codex-cli","status":"running","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"},"sessionState":null,"latestCheckpoint":null,"latestDispatch":` + expectedDispatch + `,"latestHarnessRun":` + expectedHarness + `,"harnessControl":` + expectedControl + `,"harnessSuggestedCommands":["aios harness status --session s-09 --json","aios harness resume --session s-09","aios harness stop --session s-09"],"latestSkillCandidate":` + expectedCandidate + `,"recentSkillCandidates":[],"latestQualityGate":` + expectedQuality + `,"dispatchHindsight":null,"dispatchFixHint":null,"suggestedCommands":[],"warnings":[]}`,
		},
		{
			name: "provider-fallback-any-latest",
			files: map[string]string{
				".aios/context-db/sessions/s-01/meta.json": `{"sessionId":"s-01","agent":"codex-cli","status":"completed","createdAt":"2026-04-01T10:00:00.000Z","updatedAt":"2026-04-01T10:30:00.000Z"}`,
			},
			options:  `{"provider":"claude"}`,
			expected: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","selection":{"sessionId":"s-01","provider":"codex","agent":"codex-cli","source":"any-latest"},"session":{"sessionId":"s-01","agent":"codex-cli","status":"completed","createdAt":"2026-04-01T10:00:00.000Z","updatedAt":"2026-04-01T10:30:00.000Z"},"sessionState":null,"latestCheckpoint":null,"latestDispatch":null,"latestHarnessRun":null,"harnessControl":{"schemaVersion":1,"kind":"solo-harness.control","sessionId":"s-01","stopRequested":false,"reason":"","requestedAt":null,"updatedAt":"2026-04-01T12:00:00.000Z"},"harnessSuggestedCommands":[],"latestSkillCandidate":null,"recentSkillCandidates":[],"latestQualityGate":null,"dispatchHindsight":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","sessionId":"s-01","provider":"codex","artifacts":[],"pairsAnalyzed":0,"comparedJobs":0,"resolvedBlockedTurns":0,"repeatedBlockedTurns":0,"regressions":0,"topRepeatedJobs":[],"topRepeatedFailureClasses":[],"lessons":[]},"dispatchFixHint":null,"suggestedCommands":["aios orchestrate --session s-01 --dispatch local --execute dry-run","aios learn-eval --session s-01"],"warnings":["No checkpoints found for this session yet.","No dispatch artifact found for this session yet."]}`,
		},
		{
			name:     "explicit-missing-meta-warnings",
			files:    map[string]string{},
			options:  `{"sessionId":"s-missing","provider":"codex"}`,
			expected: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","selection":{"sessionId":"s-missing","provider":"codex","agent":"","source":"explicit"},"session":null,"sessionState":null,"latestCheckpoint":null,"latestDispatch":null,"latestHarnessRun":null,"harnessControl":{"schemaVersion":1,"kind":"solo-harness.control","sessionId":"s-missing","stopRequested":false,"reason":"","requestedAt":null,"updatedAt":"2026-04-01T12:00:00.000Z"},"harnessSuggestedCommands":[],"latestSkillCandidate":null,"recentSkillCandidates":[],"latestQualityGate":null,"dispatchHindsight":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","sessionId":null,"provider":null,"artifacts":[],"pairsAnalyzed":0,"comparedJobs":0,"resolvedBlockedTurns":0,"repeatedBlockedTurns":0,"regressions":0,"topRepeatedJobs":[],"topRepeatedFailureClasses":[],"lessons":[]},"dispatchFixHint":null,"suggestedCommands":["aios orchestrate --session s-missing --dispatch local --execute dry-run","aios learn-eval --session s-missing"],"warnings":["Session meta.json missing or unreadable.","No checkpoints found for this session yet.","No dispatch artifact found for this session yet."]}`,
		},
	}
	_, _, _, _ = expectedDispatch, expectedCandidate, expectedQuality, expectedControl

	at, err := time.Parse(time.RFC3339Nano, nowISO)
	if err != nil {
		t.Fatal(err)
	}

	for _, row := range cases {
		t.Run(row.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, row.files)
			data := testContext(root)
			defer data.Close()

			owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }}
			request, _ := p.Stringify(p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("op", p.Str("team-hud-state")), p.Field("inputs", parseJSON(t, row.options))), 0)
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			actual, err := p.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			native, _ := p.Stringify(actual, 0)
			source, _ := p.Stringify(parseJSON(t, row.expected), 0)
			if !bytes.Equal(native, source) {
				t.Fatalf("original HUD state changed\nnative=%s\nsource=%s", native, source)
			}
			if row.legacyJournalMigrated {
				if _, err = os.Stat(filepath.Join(root, ".aios/context-db/sessions/s-09/artifacts/worker-journal")); err != nil {
					t.Fatal("canonical journal read migration omitted", err)
				}
			}
		})
	}
}
