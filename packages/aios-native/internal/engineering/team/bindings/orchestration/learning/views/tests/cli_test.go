package views_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestCandidateCLIOriginalDefaultsNumericPrefixesAndProviderErrors(t *testing.T) {
	registry := defaultRegistry()
	fields := []string{"action", "provider", "sessionId", "resumeSessionId", "skillCandidateLimit", "draftId", "outputPath", "json"}

	cases := []struct {
		name     string
		args     []string
		help     bool
		expected string
		errMsg   string
	}{
		{
			name:     "defaults",
			args:     []string{},
			expected: `{"action":"export","provider":"codex","sessionId":"","resumeSessionId":"","skillCandidateLimit":0,"draftId":"","outputPath":"","json":false}`,
		},
		{
			name:     "list-with-numeric-prefix-and-uppercase-provider",
			args:     []string{"LIST", "--provider", "CLAUDE", "--session", "s-1", "--resume", "s-0", "--draft-id", "d-1", "--skill-candidate-limit", "5px", "--json"},
			expected: `{"action":"list","provider":"claude","sessionId":"s-1","resumeSessionId":"s-0","skillCandidateLimit":5,"draftId":"d-1","outputPath":"","json":true}`,
		},
		{
			name:     "export-with-equals-syntax",
			args:     []string{"export", "--provider=gemini", "--output=reports/out.md", "--skill-candidate-limit=12abc"},
			expected: `{"action":"export","provider":"gemini","sessionId":"","resumeSessionId":"","skillCandidateLimit":12,"draftId":"","outputPath":"reports/out.md","json":false}`,
		},
		{
			name:     "help-flag",
			args:     []string{"--help"},
			help:     true,
			expected: `{"action":"export","provider":"codex","sessionId":"","resumeSessionId":"","skillCandidateLimit":0,"draftId":"","outputPath":"","json":false}`,
		},
		{
			name:     "missing-provider-value-triggers-help",
			args:     []string{"list", "--provider"},
			help:     true,
			expected: `{"action":"list","provider":"codex","sessionId":"","resumeSessionId":"","skillCandidateLimit":0,"draftId":"","outputPath":"","json":false}`,
		},
		{
			name:   "invalid-action",
			args:   []string{"promote"},
			errMsg: "team skill-candidates action must be one of: list, export",
		},
		{
			name:   "zero-skill-candidate-limit",
			args:   []string{"list", "--skill-candidate-limit", "0"},
			errMsg: "--skill-candidate-limit must be a positive integer",
		},
		{
			name:   "non-numeric-skill-candidate-limit",
			args:   []string{"list", "--skill-candidate-limit", "abc"},
			errMsg: "--skill-candidate-limit must be a positive integer",
		},
		{
			name:   "list-with-output-flag",
			args:   []string{"list", "--output", "reports/out.md"},
			errMsg: "--output is only supported by team skill-candidates export",
		},
		{
			name:   "unknown-provider",
			args:   []string{"list", "--provider", "unknown"},
			errMsg: "--provider must be one of: codex, claude, gemini",
		},
		{
			name:   "unsupported-team-provider",
			args:   []string{"list", "--provider", "opencode"},
			errMsg: "--provider must be one of: codex, claude, gemini",
		},
	}

	for _, row := range cases {
		t.Run(row.name, func(t *testing.T) {
			if row.errMsg != "" {
				root := t.TempDir()
				install := t.TempDir()
				var output bytes.Buffer
				owner := &views.Operations{Registry: registry}
				err := cli.Run(context.Background(), "team", append([]string{"skill-candidates"}, row.args...), bytes.NewReader(nil), cli.Config{
					Workspace:    root,
					Installation: install,
					Application:  team.Application{Operations: owner},
					Output:       &output,
					Error:        io.Discard,
				})
				if err == nil || err.Error() != row.errMsg {
					t.Fatalf("original parser/provider error changed: got %v want %q", err, row.errMsg)
				}
				if output.Len() != 0 {
					t.Fatal("failed CLI emitted an operation result", output.String())
				}
				return
			}
			value, help, err := cli.ParseCandidates(row.args)
			if err != nil || help != row.help {
				t.Fatalf("ParseCandidates(%v) = (%v, %v, %v), want help=%v err=nil", row.args, value, help, err, row.help)
			}
			selected := p.Obj()
			for _, field := range fields {
				selected.Set(field, value.Get(field))
			}
			actual, _ := p.Stringify(selected, 0)
			expected, _ := p.Stringify(parseJSON(t, row.expected), 0)
			if !bytes.Equal(actual, expected) {
				t.Fatalf("source declared CLI options\nnative=%s\nsource=%s", actual, expected)
			}
		})
	}
}

func TestDefaultCandidateOperationsRefuseMissingRegistryBeforeStateEffects(t *testing.T) {
	root := t.TempDir()
	install := t.TempDir()
	// Explicit missing-registry assembly remains fail-closed. The normal factory
	// now supplies the actual canonical Execution catalogue by default.
	app, err := collaboration.New(collaboration.Config{
		Workspace:    root,
		Installation: install,
		Subagent:     team.Application{Operations: &views.Operations{}},
		Output:       io.Discard,
		Error:        io.Discard,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if app.Team.Operations == nil {
		t.Fatal("default canonical operations assembly absent")
	}
	_, err = app.Team.Operations.Candidates(context.Background(), "list", p.Obj())
	if err == nil || err.Error() != "canonical Team operations provider registry binding unavailable" {
		t.Fatal("missing owner became a synthesized default registry", err)
	}
	if app.Context.Data != nil {
		t.Fatal("failed registry observation opened storage")
	}
	if _, err = os.Stat(filepath.Join(root, "memory/context-db")); !os.IsNotExist(err) {
		t.Fatal("failed owner lookup created candidate artifact state", err)
	}
}

type failingRegistry struct{ err error }

func (f failingRegistry) Provider(context.Context, string) (views.ProviderInfo, error) {
	return views.ProviderInfo{}, f.err
}
func (f failingRegistry) FromRuntime(context.Context, string) (string, bool, error) {
	return "", false, f.err
}

func TestCandidateRegistryAndCancellationKeepOriginalErrors(t *testing.T) {
	failure := errors.New("original registry owner failure")
	owner := &views.Operations{Registry: failingRegistry{failure}}
	_, err := owner.Candidates(context.Background(), "list", p.Obj())
	if err != failure {
		t.Fatal("registry owner error identity lost", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = owner.Candidates(ctx, "list", p.Obj())
	if err != context.Canceled {
		t.Fatal("original cancellation lost behind registry error", err)
	}
}
