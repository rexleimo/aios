package views_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestStatusCLIOriginalParserAndActualTerminalOutput(t *testing.T) {
	registry := defaultRegistry()
	fields := []string{
		"provider", "sessionId", "resumeSessionId", "preset", "watch", "fast",
		"showSkillCandidates", "skillCandidateView", "skillCandidateLimit",
		"exportSkillCandidatePatchTemplate", "draftId", "json", "intervalMs", "watchdog",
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
			expected: `{"provider":"codex","sessionId":"","resumeSessionId":"","preset":"focused","watch":false,"fast":false,"showSkillCandidates":false,"skillCandidateView":"inline","skillCandidateLimit":0,"exportSkillCandidatePatchTemplate":false,"draftId":"","json":false,"intervalMs":1000,"watchdog":false}`,
		},
		{
			name:     "positional-and-flags",
			args:     []string{"s-pos", "--provider", "CLAUDE", "--preset", "FULL", "-w", "--fast", "--no-fast", "--show-skill-candidates", "detail", "--skill-candidate-limit", "3px", "--draft-id", "d-1", "--interval-ms", "auto", "--watchdog", "--json"},
			expected: `{"provider":"claude","sessionId":"s-pos","resumeSessionId":"","preset":"full","watch":true,"fast":false,"showSkillCandidates":true,"skillCandidateView":"detail","skillCandidateLimit":3,"exportSkillCandidatePatchTemplate":false,"draftId":"d-1","json":true,"intervalMs":"auto","watchdog":true}`,
		},
		{
			name:     "help-flag",
			args:     []string{"--help"},
			help:     true,
			expected: `{"provider":"codex","sessionId":"","resumeSessionId":"","preset":"focused","watch":false,"fast":false,"showSkillCandidates":false,"skillCandidateView":"inline","skillCandidateLimit":0,"exportSkillCandidatePatchTemplate":false,"draftId":"","json":false,"intervalMs":1000,"watchdog":false}`,
		},
		{
			name:     "missing-preset-value-triggers-help",
			args:     []string{"--preset"},
			help:     true,
			expected: `{"provider":"codex","sessionId":"","resumeSessionId":"","preset":"focused","watch":false,"fast":false,"showSkillCandidates":false,"skillCandidateView":"inline","skillCandidateLimit":0,"exportSkillCandidatePatchTemplate":false,"draftId":"","json":false,"intervalMs":1000,"watchdog":false}`,
		},
		{
			name:   "invalid-preset",
			args:   []string{"--preset", "bogus"},
			errMsg: "--preset must be one of: minimal, focused, full",
		},
		{
			name:   "invalid-interval-ms",
			args:   []string{"--interval-ms", "0"},
			errMsg: "--interval-ms must be a positive integer or \"auto\"",
		},
		{
			name:   "invalid-provider",
			args:   []string{"--provider", "bogus"},
			errMsg: "--provider must be one of: codex, claude, gemini",
		},
	}

	for _, row := range parserCases {
		t.Run("parser-"+row.name, func(t *testing.T) {
			if row.errMsg != "" {
				var output bytes.Buffer
				err := cli.Run(context.Background(), "team", append([]string{"status"}, row.args...), nil, cli.Config{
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
			value, help, err := cli.ParseStatus(row.args)
			if err != nil || help != row.help {
				t.Fatalf("ParseStatus(%v) = (%v, %v, %v), want help=%v err=nil", row.args, value, help, err, row.help)
			}
			selected := j.Obj()
			for _, field := range fields {
				selected.Set(field, value.Get(field))
			}
			actual, _ := j.Stringify(selected, 0)
			expected, _ := j.Stringify(parseJSON(t, row.expected), 0)
			if !bytes.Equal(actual, expected) {
				t.Fatalf("original status options\nnative=%s\nsource=%s", actual, expected)
			}
		})
	}

	at, err := time.Parse(time.RFC3339Nano, "2026-04-01T12:00:00.000Z")
	if err != nil {
		t.Fatal(err)
	}
	sessionFiles := map[string]string{
		".aios/context-db/sessions/s-01/meta.json":            `{"sessionId":"s-01","agent":"codex-cli","status":"running","goal":"Terminal status","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"}`,
		".aios/context-db/sessions/s-01/l1-checkpoints.jsonl": "{\"seq\":1,\"status\":\"running\",\"summary\":\"Active\"}\n",
	}

	actualCases := []struct {
		name     string
		files    map[string]string
		args     []string
		exitCode int
		stdout   string
	}{
		{
			name:     "empty-workspace-exit-1",
			files:    map[string]string{},
			args:     []string{"--provider", "codex"},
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
			name:     "text-output-exit-0",
			files:    sessionFiles,
			args:     []string{"--provider", "codex"},
			exitCode: 0,
			stdout: "AIOS HUD (focused)\n" +
				"session=s-01 | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T11:59:00.000Z\n\n" +
				"Goal: Terminal status\n" +
				"Checkpoint: #1 running - Active\n\n" +
				"Dispatch: (none)\n\n\n\n" +
				"Warnings:\n" +
				"- No dispatch artifact found for this session yet.\n\n" +
				"Next:\n" +
				"- aios orchestrate --session s-01 --dispatch local --execute dry-run\n" +
				"- aios learn-eval --session s-01\n\n",
		},
		{
			name:     "json-output-exit-0",
			files:    sessionFiles,
			args:     []string{"--provider", "codex", "--json"},
			exitCode: 0,
			stdout: func() string {
				v := parseJSON(t, `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","selection":{"sessionId":"s-01","provider":"codex","agent":"codex-cli","source":"provider-latest"},"session":{"sessionId":"s-01","agent":"codex-cli","status":"running","goal":"Terminal status","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"},"sessionState":null,"latestCheckpoint":{"seq":1,"status":"running","summary":"Active"},"latestDispatch":null,"latestHarnessRun":null,"harnessControl":{"schemaVersion":1,"kind":"solo-harness.control","sessionId":"s-01","stopRequested":false,"reason":"","requestedAt":null,"updatedAt":"2026-04-01T12:00:00.000Z"},"harnessSuggestedCommands":[],"latestSkillCandidate":null,"recentSkillCandidates":[],"latestQualityGate":null,"dispatchHindsight":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","sessionId":"s-01","provider":"codex","artifacts":[],"pairsAnalyzed":0,"comparedJobs":0,"resolvedBlockedTurns":0,"repeatedBlockedTurns":0,"regressions":0,"topRepeatedJobs":[],"topRepeatedFailureClasses":[],"lessons":[]},"dispatchFixHint":null,"suggestedCommands":["aios orchestrate --session s-01 --dispatch local --execute dry-run","aios learn-eval --session s-01"],"warnings":["No dispatch artifact found for this session yet."]}`)
				b, _ := j.Stringify(v, 2)
				return string(b) + "\n"
			}(),
		},
	}

	for _, row := range actualCases {
		t.Run("actual-"+row.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, row.files)
			data := testContext(root, "AIOS_WATCH_STALLED_MS", "1000")
			defer data.Close()

			owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }}
			var output, stderr bytes.Buffer
			err := cli.Run(context.Background(), "team", append([]string{"status"}, row.args...), nil, cli.Config{
				Workspace:    root,
				Installation: t.TempDir(),
				Application:  team.Application{Operations: owner},
				Output:       &output,
				Error:        &stderr,
			})
			if row.exitCode == 0 && err != nil {
				t.Fatal(err)
			}
			if row.exitCode != 0 {
				var status interface{ ExitCode() int }
				if !errors.As(err, &status) || status.ExitCode() != row.exitCode {
					t.Fatal("source status exit changed", err)
				}
			}
			if output.String() != text16.UTF8(row.stdout) || stderr.Len() != 0 {
				t.Fatalf("actual CLI status bytes\nnative=%q\nsource=%q\nstderr=%q", output.String(), text16.UTF8(row.stdout), stderr.String())
			}
		})
	}
}
