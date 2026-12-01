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
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "guard-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name, NativeRoot, Agent, Provider string
			TeamSupported                     bool
			RuntimeEnv                        map[string]string
			Options                           application.Options
			Expected                          application.Result
			Warnings, Logs                    []string
		}
	}
	if err = text16.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			root := t.TempDir()
			copyFixture(t, c.NativeRoot, root)
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
				t.Setenv(key, root)
			}
			t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
			t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
			t.Setenv("AIOS_SUBAGENT_CLIENT", "")
			for key, value := range c.RuntimeEnv {
				t.Setenv(key, value)
			}
			var warnings, output bytes.Buffer
			app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: execution.LaunchContext{CWD: root, InstallRoot: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Env: os.Environ()}, Registry: fixtureRegistry{runtime: c.Agent, provider: c.Provider, team: c.TeamSupported}, Actions: fixtureActions{}, Output: &output, Error: &warnings})
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			actual, err := app.Team.Orchestrate(context.Background(), c.Options)
			if err != nil {
				t.Fatal(err)
			}
			if actual.ExitCode != c.Expected.ExitCode || (actual.Report == nil) != (c.Expected.Report == nil) {
				t.Fatal("source public guard return shape changed", actual, c.Expected)
			}
			expected := ""
			if len(c.Warnings) > 0 {
				expected = text16.UTF8(strings.Join(c.Warnings, "\n")) + "\n"
			}
			if warnings.String() != expected {
				t.Fatalf("warning bytes native=%q source=%q", warnings.String(), expected)
			}
			if output.Len() != 0 || len(c.Logs) != 0 {
				t.Fatal("text guard emitted a normal report", output.String(), c.Logs)
			}
		})
	}
}

type rejectedWarning struct{ err error }

func (w rejectedWarning) Write([]byte) (int, error) { return 0, w.err }
func TestWarningCallbackOriginalErrorIsNotFlattened(t *testing.T) {
	root := t.TempDir()
	failure := errors.New("original warning writer error")
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Output: io.Discard, Error: rejectedWarning{failure}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	_, err = app.Team.Orchestrate(context.Background(), application.Options{Mode: "live", Dispatch: "local", Format: "text"})
	if err != failure {
		t.Fatal("original callback error identity lost", err)
	}
}
