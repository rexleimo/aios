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
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestCandidateCLIOriginalDefaultsNumericPrefixesAndProviderErrors(t *testing.T) {
	base := os.Getenv("TEAM_COMPLETION_SANDBOX")
	raw, err := os.ReadFile(filepath.Join(base, "candidate-cli-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	var registry providerFixture
	original, err := os.ReadFile(filepath.Join(base, "candidate-public-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = text16.Unmarshal(original, &registry); err != nil {
		t.Fatal(err)
	}
	for _, choice := range fixture.Get("choices").Items {
		registry.Choices = append(registry.Choices, choice.Text)
	}
	for index, row := range fixture.Get("cases").Items {
		t.Run(j.Num(float64(index)).JSString(), func(t *testing.T) {
			args := []string{}
			for _, arg := range row.Get("args").Items {
				args = append(args, arg.Text)
			}
			if message := row.Get("error"); message.Kind == j.String {
				root := t.TempDir()
				var output bytes.Buffer
				owner := &views.Operations{Registry: registry}
				err := cli.Run(context.Background(), "team", append([]string{"skill-candidates"}, args...), bytes.NewReader(nil), cli.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Application: team.Application{Operations: owner}, Output: &output, Error: io.Discard})
				if err == nil || err.Error() != message.Text {
					t.Fatal("original parser/provider error changed", err, message.Text)
				}
				if output.Len() != 0 {
					t.Fatal("failed CLI emitted an operation result", output.String())
				}
				return
			}
			value, help, err := cli.ParseCandidates(args)
			if err != nil || help != row.Get("help").Bool {
				t.Fatal(value, help, err)
			}
			selected := j.Obj()
			for _, field := range fixture.Get("fields").Items {
				selected.Set(field.Text, value.Get(field.Text))
			}
			actual, _ := j.Stringify(selected, 0)
			expected, _ := j.Stringify(row.Get("expected"), 0)
			if !bytes.Equal(actual, expected) {
				t.Fatalf("source declared CLI options native=%s source=%s", actual, expected)
			}
		})
	}
}

func TestDefaultCandidateOperationsRefuseMissingRegistryBeforeStateEffects(t *testing.T) {
	root := t.TempDir()
	// Explicit missing-registry assembly remains fail-closed. The normal factory
	// now supplies the actual canonical Execution catalogue by default.
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Subagent: team.Application{Operations: &views.Operations{}}, Output: io.Discard, Error: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if app.Team.Operations == nil {
		t.Fatal("default canonical operations assembly absent")
	}
	_, err = app.Team.Operations.Candidates(context.Background(), "list", j.Obj())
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
	_, err := owner.Candidates(context.Background(), "list", j.Obj())
	if err != failure {
		t.Fatal("registry owner error identity lost", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = owner.Candidates(ctx, "list", j.Obj())
	if err != context.Canceled {
		t.Fatal("original cancellation lost behind registry error", err)
	}
}
