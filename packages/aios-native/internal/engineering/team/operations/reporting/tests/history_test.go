package reporting_test

import (
	"bytes"
	"context"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func mustJSON(t *testing.T, raw string) p.Value {
	t.Helper()
	v, err := p.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse fixture json: %v", err)
	}
	return v
}

func TestOriginalHistoryProjectionAndSourceErrorsThroughPublicSDK(t *testing.T) {
	cases := []struct {
		name     string
		op       string
		inputs   string
		expected string
		wantErr  string
	}{
		{
			name:    "line-null-record-source-error",
			op:      "team-history-line",
			inputs:  `{"record":null}`,
			wantErr: "Cannot read properties of null (reading 'updatedAt')",
		},
		{
			name:     "line-minimal-no-dispatch",
			op:       "team-history-line",
			inputs:   `{"record":{"updatedAt":"2026-04-01T10:00:00.000Z","sessionId":"s-1","status":"active","goal":"Ship pure Go tests"}}`,
			expected: `"- [2026-04-01T10:00:00.000Z] | session=s-1 | status=active | dispatch=none | goal=\"Ship pure Go tests\""`,
		},
		{
			name: "line-blocked-with-insights-quality-hindsight-fix-skill",
			op:   "team-history-line",
			inputs: `{
				"record":{
					"updatedAt":"2026-04-01T10:05:00.000Z",
					"sessionId":"s-2",
					"status":"blocked",
					"dispatch":{"ok":false,"blockedJobs":2,"jobCount":5},
					"dispatchInsights":{"status":"attention","score":72,"topSignalId":"sig-loop","topSignalSeverity":"high","topActionId":"act-split"},
					"qualityGate":{"outcome":"retry-needed","failureCategory":"lint"},
					"dispatchHindsight":{"pairsAnalyzed":3,"repeatedBlockedTurns":2,"regressions":1,"topFailureClass":"timeout","topRepeatedJobId":"job-a"},
					"dispatchFixHint":{"targetId":"fix-1"},
					"skillCandidate":{"skillId":"go-tests","failureClass":"timeout","lessonCount":4},
					"goal":"Investigate recurring blocked jobs across team dispatch"
				}
			}`,
			expected: `"- [2026-04-01T10:05:00.000Z] | session=s-2 | status=blocked | dispatch=blocked blocked=2 jobs=5 | insights=attention(72) signal=sig-loop/high action=act-split | quality=failed(lint) | hindsight pairs=3 repeatBlocked=2 regressions=1 topFailure=timeout topJob=job-a | fixHint=fix-1 | skillCandidate=go-tests/timeout#4 | goal=\"Investigate recurring blocked jobs across team dispatch\""`,
		},
		{
			name: "line-ok-clear-insights-hides-signal-and-clips-goal",
			op:   "team-history-line",
			inputs: `{
				"record":{
					"sessionId":"s-3",
					"dispatch":{"ok":true,"jobCount":3},
					"dispatchInsights":{"status":"clear","score":100,"topSignalId":"ignored","topActionId":"ignored"},
					"qualityGate":{"outcome":"success","categoryRef":"cat-ok"},
					"goal":"1234567890123456789012345678901234567890123456789012345678901234567890123456789012345"
				}
			}`,
			expected: `"- session=s-3 | dispatch=ok jobs=3 | insights=clear(100) | quality=ok(cat-ok) | goal=\"1234567890123456789012345678901234567890123456789012345678901234567890123456789...\""`,
		},
		{
			name:     "insights-null-input-returns-null",
			op:       "team-history-insights",
			inputs:   `{"dispatchInsights":null}`,
			expected: `null`,
		},
		{
			name: "insights-extracts-top-signal-and-action",
			op:   "team-history-insights",
			inputs: `{
				"dispatchInsights":{
					"status":"attention",
					"score":64.9,
					"signals":[{"id":"sig-1","severity":"warn"},{"id":"sig-2","severity":"info"}],
					"suggestedActions":[{"id":"act-1"}]
				}
			}`,
			expected: `{"status":"attention","score":64,"topSignalId":"sig-1","topSignalSeverity":"warn","signalCount":2,"topActionId":"act-1"}`,
		},
		{
			name: "summary-aggregates-and-sorts-top-counters",
			op:   "team-history-summary",
			inputs: `{
				"records":[
					{
						"dispatch":{"ok":false},
						"dispatchHindsight":{"pairsAnalyzed":2,"repeatedBlockedTurns":1,"topFailureClass":"timeout","topRepeatedJobId":"job-b"},
						"dispatchFixHint":{"targetId":"fix-1"},
						"skillCandidate":{"skillId":"skill-a","failureClass":"timeout"},
						"dispatchInsights":{"topSignalId":"sig-1"},
						"qualityGate":{"outcome":"retry-needed","failureCategory":"lint"}
					},
					{
						"dispatch":{"ok":false},
						"dispatchHindsight":{"pairsAnalyzed":1,"regressions":1,"topFailureClass":"timeout","topRepeatedJobId":"job-a"},
						"dispatchFixHint":{"targetId":"fix-1"},
						"skillCandidate":{"skillId":"skill-a","failureClass":"timeout"},
						"dispatchInsights":{"topSignalId":"sig-2"},
						"qualityGate":{"outcome":"failed","failureCategory":"lint"}
					},
					{
						"dispatch":{"ok":true},
						"dispatchHindsight":{"pairsAnalyzed":1,"repeatedBlockedTurns":0,"regressions":0,"topFailureClass":"auth","topRepeatedJobId":"job-a"},
						"skillCandidate":{"skillId":"skill-b","scope":"repo"},
						"dispatchInsights":{"topSignalId":"sig-1"},
						"qualityGate":{"outcome":"success","failureCategory":"ignored"}
					}
				]
			}`,
			expected: `{
				"total":3,
				"dispatchBlocked":2,
				"hindsightUnstable":2,
				"topFailures":[{"failureClass":"timeout","count":2},{"failureClass":"auth","count":1}],
				"topQualityFailures":[{"failureCategory":"lint","count":2}],
				"topFixHints":[{"targetId":"fix-1","count":2}],
				"topJobs":[{"jobId":"job-a","count":2},{"jobId":"job-b","count":1}],
				"topSkillCandidates":[
					{"skillId":"skill-a","failureClass":"timeout","scope":null,"count":2},
					{"skillId":"skill-b","failureClass":null,"scope":"repo","count":1}
				],
				"topInsightSignals":[{"signalId":"sig-1","count":2},{"signalId":"sig-2","count":1}]
			}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request, err := p.Stringify(p.Obj(
				p.Field("schemaVersion", p.Num(1)),
				p.Field("op", p.Str(tc.op)),
				p.Field("inputs", mustJSON(t, tc.inputs)),
			), 0)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			err = cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{})
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatal("original history error changed", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			actual, err := p.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got, _ := p.Stringify(actual, 0)
			want, _ := p.Stringify(mustJSON(t, tc.expected), 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("original history projection changed\nnative=%s\nsource=%s", got, want)
			}
		})
	}
}
