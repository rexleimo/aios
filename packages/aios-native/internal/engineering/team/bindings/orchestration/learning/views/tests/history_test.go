package views_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestActualHistoryCanonicalSessionsAndSourceFilteringThroughPublicSDK(t *testing.T) {
	registry := defaultRegistry()
	const nowISO = "2026-04-01T12:00:00.000Z"

	dispatchBlocked := `{"persistedAt":"2026-04-01T11:50:00.000Z","dispatchRun":{"ok":false,"mode":"dry-run","executorRegistry":["local-dry-run"],"jobRuns":[{"jobId":"job-1","jobType":"implement","role":"builder","status":"blocked","workItemRefs":[],"turn":{"outcome":"blocked","error":"lint failed","nextStateRefs":["category:lint"]}}],"finalOutputs":[]},"dispatchPlan":{"mode":"dry-run","jobs":[{"jobId":"job-1","jobType":"implement","role":"builder"}]}}`
	dispatchOK := `{"persistedAt":"2026-04-01T10:30:00.000Z","dispatchRun":{"ok":true,"mode":"dry-run","executorRegistry":["local-dry-run"],"jobRuns":[{"jobId":"job-2","jobType":"verify","role":"verifier","status":"done","workItemRefs":[],"turn":{"outcome":"completed"}}],"finalOutputs":[]},"dispatchPlan":{"mode":"dry-run","jobs":[{"jobId":"job-2","jobType":"verify","role":"verifier"}]}}`
	candAlpha := `{"kind":"learn-eval.skill-candidate","persistedAt":"2026-04-01T11:51:00.000Z","generatedAt":"2026-04-01T11:51:00.000Z","candidate":{"skillId":"fixture-skill","scope":"repo","patchHint":"Run lint"},"lessonCluster":{"failureClass":"lint-error","kind":"repeated","count":2},"evidence":{"sourceArtifactPath":"a.json"},"review":{"mode":"manual","status":"candidate","sourceDraftTargetId":"draft-alpha"}}`
	qFailLint := `{"id":"ev-1","seq":1,"ts":"2026-04-01T11:52:00.000Z","kind":"verification.quality-gate","turn":{"turnId":"t-1","outcome":"failed","environment":"local","nextStateRefs":["category:lint.eslint"]}}`
	qPass := `{"id":"ev-2","seq":1,"ts":"2026-04-01T10:31:00.000Z","kind":"verification.quality-gate","turn":{"turnId":"t-2","outcome":"passed","environment":"local","nextStateRefs":[]}}`

	workspaceFiles := map[string]string{
		".aios/context-db/sessions/s-02/meta.json":                                       `{"sessionId":"s-02","agent":"codex-cli","status":"running","goal":"Fix lint","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:55:00.000Z"}`,
		".aios/context-db/sessions/s-02/l2-events.jsonl":                                 qFailLint + "\n",
		".aios/context-db/sessions/s-02/artifacts/dispatch-run-20260401T115000Z.json":    dispatchBlocked,
		".aios/context-db/sessions/s-02/artifacts/skill-candidate-20260401T115100Z.json": candAlpha,
		".aios/context-db/sessions/s-01/meta.json":                                       `{"sessionId":"s-01","agent":"codex-cli","status":"completed","goal":"Ship build","createdAt":"2026-04-01T10:00:00.000Z","updatedAt":"2026-04-01T10:35:00.000Z"}`,
		".aios/context-db/sessions/s-01/l2-events.jsonl":                                 qPass + "\n",
		".aios/context-db/sessions/s-01/artifacts/dispatch-run-20260401T103000Z.json":    dispatchOK,
		".aios/context-db/sessions/s-claude/meta.json":                                   `{"sessionId":"s-claude","agent":"claude-code","status":"running","goal":"Other provider","createdAt":"2026-04-01T11:59:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"}`,
	}

	emptyHindsight := `{"pairsAnalyzed":0,"comparedJobs":0,"resolvedBlockedTurns":0,"repeatedBlockedTurns":0,"regressions":0,"topFailureClass":null,"topRepeatedJobId":null}`
	recS02 := `{"sessionId":"s-02","updatedAt":"2026-04-01T11:55:00.000Z","status":"running","goal":"Fix lint","dispatchInsights":null,"dispatch":{"ok":false,"jobCount":1,"blockedJobs":1,"artifactPath":".aios/context-db/sessions/s-02/artifacts/dispatch-run-20260401T115000Z.json"},"dispatchHindsight":` + emptyHindsight + `,"qualityGate":{"outcome":"failed","categoryRef":"category:lint.eslint","failureCategory":"lint.eslint"},"dispatchFixHint":null,"skillCandidate":{"skillId":"fixture-skill","scope":"repo","failureClass":"lint-error","lessonKind":"repeated","lessonCount":2,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-alpha","artifactPath":".aios/context-db/sessions/s-02/artifacts/skill-candidate-20260401T115100Z.json"}}`
	recS02Fast := `{"sessionId":"s-02","updatedAt":"2026-04-01T11:55:00.000Z","status":"running","goal":"Fix lint","dispatchInsights":null,"dispatch":{"ok":false,"jobCount":1,"blockedJobs":1,"artifactPath":".aios/context-db/sessions/s-02/artifacts/dispatch-run-20260401T115000Z.json"},"dispatchHindsight":null,"qualityGate":{"outcome":"failed","categoryRef":"category:lint.eslint","failureCategory":"lint.eslint"},"dispatchFixHint":null,"skillCandidate":{"skillId":"fixture-skill","scope":"repo","failureClass":"lint-error","lessonKind":"repeated","lessonCount":2,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-alpha","artifactPath":".aios/context-db/sessions/s-02/artifacts/skill-candidate-20260401T115100Z.json"}}`
	recS01 := `{"sessionId":"s-01","updatedAt":"2026-04-01T10:35:00.000Z","status":"completed","goal":"Ship build","dispatchInsights":null,"dispatch":{"ok":true,"jobCount":1,"blockedJobs":0,"artifactPath":".aios/context-db/sessions/s-01/artifacts/dispatch-run-20260401T103000Z.json"},"dispatchHindsight":` + emptyHindsight + `,"qualityGate":{"outcome":"passed","categoryRef":null,"failureCategory":null},"dispatchFixHint":null,"skillCandidate":null}`

	cases := []struct {
		name           string
		options        string
		expectedSDK    string
		expectedResult string
		stdout         string
	}{
		{
			name:           "default-codex-sessions-sorted-descending",
			options:        `{"provider":"codex","limit":5}`,
			expectedSDK:    `{"exitCode":0}`,
			expectedResult: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","agent":"codex-cli","limit":5,"fast":false,"qualityFailedOnly":false,"qualityCategory":null,"qualityCategoryPrefix":null,"qualityCategoryPrefixes":null,"qualityCategoryPrefixMode":"any","draftId":null,"since":null,"status":null,"summary":{"total":2,"dispatchBlocked":1,"hindsightUnstable":0,"topFailures":[],"topQualityFailures":[{"failureCategory":"lint.eslint","count":1}],"topFixHints":[],"topJobs":[],"topSkillCandidates":[{"skillId":"fixture-skill","failureClass":"lint-error","scope":"repo","count":1}],"topInsightSignals":[]},"records":[` + recS02 + `,` + recS01 + `]}`,
			stdout: "AIOS Team History (provider=codex agent=codex-cli)\n" +
				"\n" +
				"Summary: sessions=2 dispatchBlocked=1 hindsightUnstable=0 topFailures=none topQualityFailures=lint.eslint=1 topFixHints=none topJobs=none topSkillCandidates=fixture-skill/lint-error=1 topInsightSignals=none\n" +
				"- [2026-04-01T11:55:00.000Z] | session=s-02 | status=running | dispatch=blocked blocked=1 jobs=1 | quality=failed(lint.eslint) | skillCandidate=fixture-skill/lint-error#2 | goal=\"Fix lint\"\n" +
				"- [2026-04-01T10:35:00.000Z] | session=s-01 | status=completed | dispatch=ok jobs=1 | quality=passed | goal=\"Ship build\"\n\n",
		},
		{
			name:           "quality-failed-and-prefix-filter-json",
			options:        `{"provider":"codex","qualityFailedOnly":true,"qualityCategoryPrefix":"lint","qualityCategoryPrefixMode":"all","json":true}`,
			expectedSDK:    `{"exitCode":0}`,
			expectedResult: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","agent":"codex-cli","limit":10,"fast":false,"qualityFailedOnly":true,"qualityCategory":null,"qualityCategoryPrefix":"lint","qualityCategoryPrefixes":["lint"],"qualityCategoryPrefixMode":"all","draftId":null,"since":null,"status":null,"summary":{"total":1,"dispatchBlocked":1,"hindsightUnstable":0,"topFailures":[],"topQualityFailures":[{"failureCategory":"lint.eslint","count":1}],"topFixHints":[],"topJobs":[],"topSkillCandidates":[{"skillId":"fixture-skill","failureClass":"lint-error","scope":"repo","count":1}],"topInsightSignals":[]},"records":[` + recS02 + `]}`,
		},
		{
			name:           "since-status-draft-and-fast-filter",
			options:        `{"provider":"codex","since":"2026-04-01T11:00:00.000Z","status":"running","draftId":"draft-alpha","fast":true}`,
			expectedSDK:    `{"exitCode":0}`,
			expectedResult: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","agent":"codex-cli","limit":10,"fast":true,"qualityFailedOnly":false,"qualityCategory":null,"qualityCategoryPrefix":null,"qualityCategoryPrefixes":null,"qualityCategoryPrefixMode":"any","draftId":"draft-alpha","since":"2026-04-01T11:00:00.000Z","status":"running","summary":{"total":1,"dispatchBlocked":1,"hindsightUnstable":0,"topFailures":[],"topQualityFailures":[{"failureCategory":"lint.eslint","count":1}],"topFixHints":[],"topJobs":[],"topSkillCandidates":[{"skillId":"fixture-skill","failureClass":"lint-error","scope":"repo","count":1}],"topInsightSignals":[]},"records":[` + recS02Fast + `]}`,
			stdout: "AIOS Team History (provider=codex agent=codex-cli)\n" +
				"Filter: draft-id=draft-alpha\n" +
				"Summary: sessions=1 dispatchBlocked=1 hindsightUnstable=0 topFailures=none topQualityFailures=lint.eslint=1 topFixHints=none topJobs=none topSkillCandidates=fixture-skill/lint-error=1 topInsightSignals=none\n" +
				"- [2026-04-01T11:55:00.000Z] | session=s-02 | status=running | dispatch=blocked blocked=1 jobs=1 | quality=failed(lint.eslint) | skillCandidate=fixture-skill/lint-error#2 | goal=\"Fix lint\"\n\n",
		},
	}

	at, err := time.Parse(time.RFC3339Nano, nowISO)
	if err != nil {
		t.Fatal(err)
	}

	for _, row := range cases {
		t.Run(row.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, workspaceFiles)
			data := testContext(root)
			defer data.Close()

			owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }}
			options := parseJSON(t, row.options)
			request, _ := p.Stringify(p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("op", p.Str("team-history")), p.Field("inputs", options)), 0)
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			value, err := p.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			actualSDK, _ := p.Stringify(value, 0)
			expectedSDK, _ := p.Stringify(parseJSON(t, row.expectedSDK), 0)
			if !bytes.Equal(actualSDK, expectedSDK) {
				t.Fatalf("original public SDK return\nnative=%s\nsource=%s", actualSDK, expectedSDK)
			}
			historyOwner, ok := any(owner).(interface {
				History(context.Context, p.Value) (application.OperationResult, error)
			})
			if !ok {
				t.Fatal("canonical public history operation absent")
			}
			result, err := historyOwner.History(context.Background(), options)
			if err != nil {
				t.Fatal(err)
			}
			expectedResVal := parseJSON(t, row.expectedResult)
			actualRes, _ := p.Stringify(result.Result, 0)
			expectedRes, _ := p.Stringify(expectedResVal, 0)
			if !bytes.Equal(actualRes, expectedRes) {
				t.Fatalf("original history result changed\nnative=%s\nsource=%s", actualRes, expectedRes)
			}
			wantStdout := row.stdout
			if wantStdout == "" && options.Get("json").Bool {
				encoded, _ := p.Stringify(expectedResVal, 2)
				wantStdout = string(encoded) + "\n"
			}
			if result.Output != wantStdout {
				t.Fatalf("original history bytes changed\nnative=%q\nsource=%q", result.Output, wantStdout)
			}
		})
	}
}
