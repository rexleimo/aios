package views_test

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestHistoryCLIOriginalParserAndActualSessionOutput(t *testing.T) {
	registry := defaultRegistry()
	fields := []string{
		"provider", "limit", "concurrency", "fast", "qualityFailedOnly",
		"qualityCategory", "qualityCategoryPrefix", "qualityCategoryPrefixMode",
		"draftId", "since", "status", "json",
	}

	parserCases := []struct {
		name     string
		args     []string
		help     bool
		expected string
		errMsg   string
	}{
		{
			name:     "defaults",
			args:     []string{},
			expected: `{"provider":"codex","limit":10,"concurrency":4,"fast":false,"qualityFailedOnly":false,"qualityCategory":"","qualityCategoryPrefix":"","qualityCategoryPrefixMode":"any","draftId":"","since":"","status":"","json":false}`,
		},
		{
			name:     "full-flags-and-numeric-prefixes",
			args:     []string{"--provider", "CLAUDE", "--limit", "5px", "--concurrency=2x", "--fast", "--quality-failed-only", "--quality-category", "lint", "--quality-category-prefix", "a,b", "--quality-category-prefix-mode", "ALL", "--draft-id", "d-1", "--since", "2026-04-01T00:00:00Z", "--status", "completed", "--json"},
			expected: `{"provider":"claude","limit":5,"concurrency":2,"fast":true,"qualityFailedOnly":true,"qualityCategory":"lint","qualityCategoryPrefix":"a,b","qualityCategoryPrefixMode":"all","draftId":"d-1","since":"2026-04-01T00:00:00.000Z","status":"completed","json":true}`,
		},
		{
			name:     "help-flag",
			args:     []string{"-h"},
			help:     true,
			expected: `{"provider":"codex","limit":10,"concurrency":4,"fast":false,"qualityFailedOnly":false,"qualityCategory":"","qualityCategoryPrefix":"","qualityCategoryPrefixMode":"any","draftId":"","since":"","status":"","json":false}`,
		},
		{
			name:     "missing-limit-value-triggers-help",
			args:     []string{"--limit"},
			help:     true,
			expected: `{"provider":"codex","limit":10,"concurrency":4,"fast":false,"qualityFailedOnly":false,"qualityCategory":"","qualityCategoryPrefix":"","qualityCategoryPrefixMode":"any","draftId":"","since":"","status":"","json":false}`,
		},
		{
			name:     "invalid-since-triggers-help",
			args:     []string{"--since", "not-a-date"},
			help:     true,
			expected: `{"provider":"codex","limit":10,"concurrency":4,"fast":false,"qualityFailedOnly":false,"qualityCategory":"","qualityCategoryPrefix":"","qualityCategoryPrefixMode":"any","draftId":"","since":"","status":"","json":false}`,
		},
		{
			name:   "zero-limit",
			args:   []string{"--limit", "0"},
			errMsg: "--limit must be a positive integer",
		},
		{
			name:   "invalid-concurrency",
			args:   []string{"--concurrency", "abc"},
			errMsg: "--concurrency must be a positive integer",
		},
		{
			name:   "invalid-prefix-mode",
			args:   []string{"--quality-category-prefix-mode", "bogus"},
			errMsg: "--quality-category-prefix-mode must be one of: any, all",
		},
		{
			name:   "unknown-provider",
			args:   []string{"--provider", "unknown"},
			errMsg: "--provider must be one of: codex, claude, gemini",
		},
	}

	for _, row := range parserCases {
		t.Run("parser-"+row.name, func(t *testing.T) {
			if row.errMsg != "" {
				var output bytes.Buffer
				err := cli.Run(context.Background(), "team", append([]string{"history"}, row.args...), nil, cli.Config{
					Workspace:    t.TempDir(),
					Installation: t.TempDir(),
					Application:  team.Application{Operations: &views.Operations{Registry: registry}},
					Output:       &output,
					Error:        io.Discard,
				})
				if err == nil || err.Error() != row.errMsg || output.Len() != 0 {
					t.Fatalf("original parser error changed: got err=%v out=%q want %q", err, output.String(), row.errMsg)
				}
				return
			}
			value, help, err := cli.ParseHistory(row.args)
			if err != nil || help != row.help {
				t.Fatalf("ParseHistory(%v) = (%v, %v, %v), want help=%v err=nil", row.args, value, help, err, row.help)
			}
			selected := j.Obj()
			for _, field := range fields {
				selected.Set(field, value.Get(field))
			}
			actual, _ := j.Stringify(selected, 0)
			expected, _ := j.Stringify(parseJSON(t, row.expected), 0)
			if !bytes.Equal(actual, expected) {
				t.Fatalf("original history options\nnative=%s\nsource=%s", actual, expected)
			}
		})
	}

	sessionFiles := map[string]string{
		".aios/context-db/sessions/s-01/meta.json": `{"sessionId":"s-01","agent":"codex-cli","status":"completed","goal":"Verify CLI","createdAt":"2026-04-01T10:00:00.000Z","updatedAt":"2026-04-01T10:30:00.000Z"}`,
	}
	at, err := time.Parse(time.RFC3339Nano, "2026-04-01T12:00:00.000Z")
	if err != nil {
		t.Fatal(err)
	}

	actualCases := []struct {
		name   string
		args   []string
		stdout string
	}{
		{
			name: "text-output",
			args: []string{"--provider", "codex", "--limit", "5"},
			stdout: "AIOS Team History (provider=codex agent=codex-cli)\n" +
				"\n" +
				"Summary: sessions=1 dispatchBlocked=0 hindsightUnstable=0 topFailures=none topQualityFailures=none topFixHints=none topJobs=none topSkillCandidates=none topInsightSignals=none\n" +
				"- [2026-04-01T10:30:00.000Z] | session=s-01 | status=completed | dispatch=none | goal=\"Verify CLI\"\n\n",
		},
		{
			name: "json-output",
			args: []string{"--provider", "codex", "--limit", "5", "--json"},
			stdout: func() string {
				v := parseJSON(t, `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","agent":"codex-cli","limit":5,"fast":false,"qualityFailedOnly":false,"qualityCategory":null,"qualityCategoryPrefix":null,"qualityCategoryPrefixes":null,"qualityCategoryPrefixMode":"any","draftId":null,"since":null,"status":null,"summary":{"total":1,"dispatchBlocked":0,"hindsightUnstable":0,"topFailures":[],"topQualityFailures":[],"topFixHints":[],"topJobs":[],"topSkillCandidates":[],"topInsightSignals":[]},"records":[{"sessionId":"s-01","updatedAt":"2026-04-01T10:30:00.000Z","status":"completed","goal":"Verify CLI","dispatchInsights":null,"dispatch":null,"dispatchHindsight":{"pairsAnalyzed":0,"comparedJobs":0,"resolvedBlockedTurns":0,"repeatedBlockedTurns":0,"regressions":0,"topFailureClass":null,"topRepeatedJobId":null},"qualityGate":null,"dispatchFixHint":null,"skillCandidate":null}]}`)
				b, _ := j.Stringify(v, 2)
				return string(b) + "\n"
			}(),
		},
	}

	for _, row := range actualCases {
		t.Run("actual-"+row.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, sessionFiles)
			data := testContext(root)
			defer data.Close()

			owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }}
			var output, stderr bytes.Buffer
			err := cli.Run(context.Background(), "team", append([]string{"history"}, row.args...), nil, cli.Config{
				Workspace:    root,
				Installation: t.TempDir(),
				Application:  team.Application{Operations: owner},
				Output:       &output,
				Error:        &stderr,
			})
			if err != nil {
				t.Fatal(err)
			}
			if output.String() != text16.UTF8(row.stdout) || stderr.Len() != 0 {
				t.Fatalf("actual CLI history bytes\nnative=%q\nsource=%q\nstderr=%q", output.String(), text16.UTF8(row.stdout), stderr.String())
			}
		})
	}
}
