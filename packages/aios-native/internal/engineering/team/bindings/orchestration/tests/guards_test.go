package orchestration_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestOriginalTextGuardWarningsAndPublicReturnShape(t *testing.T) {
	cases := []struct {
		name          string
		seed          *sessionSeed
		agent         string
		provider      string
		teamSupported bool
		runtimeEnv    map[string]string
		options       application.Options
		expected      application.Result
		warnings      []string
	}{
		{
			name: "live-capability-unknown-default",
			options: application.Options{
				Blueprint: "feature",
				Task:      "Build feature",
				Mode:      "live",
				Dispatch:  "local",
				Format:    "text",
			},
			expected: application.Result{ExitCode: 1, Report: nil},
			warnings: []string{
				"[guard] refusing live execution: capability manifest has unknown surfaces (network, browser).\n" +
					"Executors: local-phase(jobs=4 unknown=network/browser)\n" +
					"Run dry-run first, then override with --force (or AIOS_ALLOW_UNKNOWN_CAPABILITIES=1) when you accept the risk.\n" +
					"Suggested:\n" +
					"- aios orchestrate feature --task \"Build feature\" --dispatch local --execute dry-run --format json\n" +
					"- aios orchestrate feature --task \"Build feature\" --force --dispatch local --execute live --format json",
			},
		},
		{
			name:          "live-capability-unknown-with-session-and-flags",
			seed:          ptrSeed(authRetriesCostSessionSeed()),
			agent:         "codex",
			provider:      "codex",
			teamSupported: true,
			options: application.Options{
				Blueprint: "feature",
				Task:      "Stabilize auth retry flow",
				Context:   "extra context",
				Session:   "synthetic",
				Limit:     5,
				Mode:      "live",
				Dispatch:  "local",
				Preflight: "none",
				Format:    "text",
			},
			expected: application.Result{ExitCode: 1, Report: nil},
			warnings: []string{
				"[guard] refusing live execution: capability manifest has unknown surfaces (network, browser).\n" +
					"Executors: local-phase(jobs=6 unknown=network/browser)\n" +
					"Run dry-run first, then override with --force (or AIOS_ALLOW_UNKNOWN_CAPABILITIES=1) when you accept the risk.\n" +
					"Suggested:\n" +
					"- aios orchestrate feature --task \"Stabilize auth retry flow\" --context \"extra context\" --session synthetic --limit 5 --dispatch local --execute dry-run --format json\n" +
					"- aios orchestrate feature --task \"Stabilize auth retry flow\" --context \"extra context\" --session synthetic --limit 5 --force --dispatch local --execute live --format json",
			},
		},
		{
			name:          "live-retry-blocked-unstable-hindsight",
			seed:          ptrSeed(unstableHindsightSessionSeed()),
			agent:         "claude-code",
			provider:      "claude",
			teamSupported: true,
			runtimeEnv: map[string]string{
				"AIOS_SUBAGENT_CLIENT":      "claude-code",
				"AIOS_SUBAGENT_CONCURRENCY": "4",
			},
			options: application.Options{
				Session:  "synthetic",
				Resume:   "synthetic",
				Retry:    true,
				Mode:     "live",
				Dispatch: "local",
				Format:   "text",
			},
			expected: application.Result{ExitCode: 1, Report: nil},
			warnings: []string{
				"[guard] refusing live --retry-blocked for session synthetic: dispatch hindsight pairs=1 repeatBlocked=1 regressions=1\n" +
					"Run: aios learn-eval --session synthetic (or retry with --dry-run / --force)\n" +
					"Suggested:\n" +
					"- aios learn-eval --session synthetic\n" +
					"- aios orchestrate --session synthetic --dispatch local --execute dry-run --format json\n" +
					"- aios team --resume synthetic --retry-blocked --provider claude --workers 4 --dry-run\n" +
					"- aios hud --session synthetic --preset full",
			},
		},
		{
			name:          "live-readiness-blocked-missing-plan",
			seed:          ptrSeed(authRetriesCostSessionSeed()),
			agent:         "codex",
			provider:      "codex",
			teamSupported: true,
			options: application.Options{
				Blueprint: "feature",
				Task:      "Blocked readiness task",
				Session:   "synthetic",
				Mode:      "live",
				Dispatch:  "local",
				Preflight: "auto",
				PlanPath:  "docs/plans/does-not-exist.md",
				Format:    "text",
			},
			expected: application.Result{ExitCode: 1, Report: map[string]any{}},
			warnings: []string{
				"[guard] refusing live execution: preflight readiness is blocked. missing_plan_artifact",
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			install := testInstallRoot(t)
			if c.seed != nil {
				seedSession(t, root, "synthetic", *c.seed)
			}
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
				t.Setenv(key, root)
			}
			t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
			t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
			t.Setenv("AIOS_SUBAGENT_CLIENT", "")
			for key, value := range c.runtimeEnv {
				t.Setenv(key, value)
			}
			var warnings, output bytes.Buffer
			app, err := collaboration.New(collaboration.Config{
				Workspace:    root,
				Installation: install,
				Caller:       execution.LaunchContext{CWD: root, InstallRoot: install, Env: os.Environ()},
				Registry:     fixtureRegistry{runtime: c.agent, provider: c.provider, team: c.teamSupported},
				Actions:      fixtureActions{},
				Output:       &output,
				Error:        &warnings,
			})
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			actual, err := app.Team.Orchestrate(context.Background(), c.options)
			if err != nil {
				t.Fatal(err)
			}
			if actual.ExitCode != c.expected.ExitCode || (actual.Report == nil) != (c.expected.Report == nil) {
				t.Fatal("source public guard return shape changed", actual, c.expected)
			}
			expected := ""
			if len(c.warnings) > 0 {
				expected = text16.UTF8(strings.Join(c.warnings, "\n")) + "\n"
			}
			if warnings.String() != expected {
				t.Fatalf("warning bytes native=%q source=%q", warnings.String(), expected)
			}
			if output.Len() != 0 {
				t.Fatal("text guard emitted a normal report", output.String())
			}
		})
	}
}

func ptrSeed(s sessionSeed) *sessionSeed { return &s }

type rejectedWarning struct{ err error }

func (w rejectedWarning) Write([]byte) (int, error) { return 0, w.err }

func TestWarningCallbackOriginalErrorIsNotFlattened(t *testing.T) {
	root := t.TempDir()
	failure := errors.New("original warning writer error")
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: testInstallRoot(t), Output: io.Discard, Error: rejectedWarning{failure}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	_, err = app.Team.Orchestrate(context.Background(), application.Options{Mode: "live", Dispatch: "local", Format: "text"})
	if err != failure {
		t.Fatal("original callback error identity lost", err)
	}
}
