package views_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type providerFixture struct {
	Providers      map[string]views.ProviderInfo
	AgentProviders map[string]string
	Choices        []string
}

func (f providerFixture) Provider(_ context.Context, name string) (views.ProviderInfo, error) {
	info := f.Providers[name]
	info.Choices = append([]string{}, f.Choices...)
	return info, nil
}
func (f providerFixture) FromRuntime(_ context.Context, runtime string) (string, bool, error) {
	provider := f.AgentProviders[runtime]
	return provider, f.Providers[provider].TeamSupported, nil
}
func copyTree(t *testing.T, source, target string) {
	t.Helper()
	if err := filepath.WalkDir(source, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, file)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0755)
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, raw, 0644)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestActualCandidateListAndExportAgainstOriginalPublicOperations(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "candidate-public-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	var registry providerFixture
	if err = text16.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			root := t.TempDir()
			copyTree(t, row.Get("nativeRoot").Text, root)
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
			defer data.Close()
			clockCalls := 0
			clock := func() time.Time {
				if clockCalls >= len(row.Get("clocks").Items) {
					t.Fatal("extra clock observation")
				}
				at, err := time.Parse(time.RFC3339Nano, row.Get("clocks").Items[clockCalls].Text)
				if err != nil {
					t.Fatal(err)
				}
				clockCalls++
				return at
			}
			owner := &views.Operations{Context: data, Registry: registry, Now: clock}
			result, err := owner.Candidates(context.Background(), row.Get("action").Text, row.Get("options"))
			if err != nil {
				t.Fatal(err)
			}
			actual := j.Obj(j.Field("exitCode", j.Num(float64(result.ExitCode))), j.Field("result", result.Result))
			got, _ := j.Stringify(actual, 0)
			want, _ := j.Stringify(row.Get("expected"), 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("original complete operation result\nnative=%s\nsource=%s", got, want)
			}
			if result.Output != row.Get("stdout").Text {
				t.Fatalf("original operation output\nnative=%q\nsource=%q", result.Output, row.Get("stdout").Text)
			}
			if clockCalls != len(row.Get("clocks").Items) {
				t.Fatal("source clock ordering changed", clockCalls)
			}
			if encoded := row.Get("artifact"); encoded.Kind == j.String {
				actual, err := os.ReadFile(filepath.Join(root, result.Result.Get("artifactPath").Text))
				if err != nil {
					t.Fatal(err)
				}
				expected, err := base64.StdEncoding.DecodeString(encoded.Text)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(actual, expected) {
					t.Fatalf("actual public template artifact bytes native=%q source=%q", actual, expected)
				}
			}
			skill, err := os.ReadFile(filepath.Join(root, ".claude/skills/fixture-skill/SKILL.md"))
			if err != nil || string(skill) != "Original public fixture skill.\n" {
				t.Fatal("operation promoted candidate into skill", err, string(skill))
			}
			// The public closed SDK uses the same actual application port. Clock is
			// reset to replay the original fixed-clock fixture, not a provider action.
			clockCalls = 0
			request, err := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str("skill-candidates-"+row.Get("action").Text)), j.Field("inputs", row.Get("options"))), 0)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err = cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			value, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			wire, _ := j.Stringify(value, 0)
			if !bytes.Equal(wire, want) {
				t.Fatalf("public SDK changed original operation return native=%s source=%s", wire, want)
			}
			clockCalls = 0
			output.Reset()
			args := []string{"skill-candidates", row.Get("action").Text}
			options := row.Get("options")
			for _, field := range []struct{ key, flag string }{{"provider", "--provider"}, {"sessionId", "--session"}, {"resumeSessionId", "--resume"}, {"draftId", "--draft-id"}, {"outputPath", "--output"}, {"skillCandidateLimit", "--skill-candidate-limit"}} {
				if value := options.Get(field.key); value.Truthy() {
					args = append(args, field.flag, value.JSString())
				}
			}
			if options.Get("json").Bool {
				args = append(args, "--json")
			}
			var stderr bytes.Buffer
			err = cli.Run(context.Background(), "team", args, bytes.NewReader(nil), cli.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Output: &output, Error: &stderr, Application: team.Application{Operations: owner}})
			if row.Get("action").Text == "list" && options.Get("outputPath").Truthy() {
				if err == nil || err.Error() != "--output is only supported by team skill-candidates export" || output.Len() != 0 {
					t.Fatal("source CLI output/action interaction changed", err, output.String())
				}
				return
			}
			if result.ExitCode == 0 && err != nil {
				t.Fatal(err)
			}
			if result.ExitCode != 0 {
				var status interface{ ExitCode() int }
				if !errors.As(err, &status) || status.ExitCode() != result.ExitCode {
					t.Fatal("public CLI business exit changed", err)
				}
			}
			if output.String() != text16.UTF8(row.Get("stdout").Text) || stderr.Len() != 0 {
				t.Fatalf("actual CLI stdout/stderr bytes differ\nstdout=%q\nsource=%q\nstderr=%q", output.String(), text16.UTF8(row.Get("stdout").Text), stderr.String())
			}
		})
	}
}
