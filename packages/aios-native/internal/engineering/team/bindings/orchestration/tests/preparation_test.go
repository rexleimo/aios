package orchestration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/routing"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type fixtureActions struct{}
type sourceClientView struct {
	ProviderClients map[string]string
	Commands        map[string]struct {
		UnattendedArgs   []string
		InsertAfterToken string
	}
}

func (f sourceClientView) Presentation(_ context.Context, provider, command string) (routing.ClientView, error) {
	row := f.Commands[command]
	return routing.ClientView{Client: f.ProviderClients[provider], Unattended: row.UnattendedArgs, InsertAfter: row.InsertAfterToken}, nil
}
func (fixtureActions) Execute(_ context.Context, action orchestration.Action, _ application.Options) (orchestration.ActionResult, error) {
	runner := ""
	for _, name := range []string{"quality-gate", "doctor", "release-status"} {
		if strings.HasPrefix(action.Command, "aios "+name) {
			runner = name
			break
		}
	}
	if runner == "" {
		return orchestration.ActionResult{Type: action.Type, SourceID: action.SourceID, Command: action.Command, Status: "skipped", Runner: "unsupported", Summary: "unsupported orchestrate action"}, nil
	}
	zero := 0
	summary := "fixture " + runner + " completed"
	if runner == "release-status" {
		summary = "release-status healthy samples=3"
	}
	return orchestration.ActionResult{Type: action.Type, SourceID: action.SourceID, Command: action.Command, Status: "passed", Runner: runner, Summary: summary, ExitCode: &zero}, nil
}
func copyFixture(t *testing.T, source, target string) {
	t.Helper()
	err := filepath.WalkDir(source, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, p)
		if err != nil {
			return err
		}
		out := filepath.Join(target, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0700)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(out, data, 0600)
	})
	if err != nil {
		t.Fatal(err)
	}
}
func differences(path string, got, want any, out *[]string) {
	if reflect.DeepEqual(got, want) || len(*out) >= 24 {
		return
	}
	g, gm := got.(map[string]any)
	w, wm := want.(map[string]any)
	if gm && wm {
		keys := []string{}
		for key := range g {
			keys = append(keys, key)
		}
		for key := range w {
			if _, ok := g[key]; !ok {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			gv, gok := g[key]
			wv, wok := w[key]
			if !gok || !wok {
				*out = append(*out, fmt.Sprintf("%s.%s presence native=%v source=%v", path, key, gok, wok))
				continue
			}
			differences(path+"."+key, gv, wv, out)
		}
		return
	}
	ga, gaok := got.([]any)
	wa, waok := want.([]any)
	if gaok && waok && len(ga) == len(wa) {
		for n := range ga {
			differences(fmt.Sprintf("%s[%d]", path, n), ga[n], wa[n], out)
		}
		return
	}
	gb, _ := json.Marshal(got)
	wb, _ := json.Marshal(want)
	*out = append(*out, fmt.Sprintf("%s native=%s source=%s", path, gb, wb))
}
func TestDefaultPreparationAgainstOriginalPublicOrchestrate(t *testing.T) {
	fixturePath := os.Getenv("TEAM_COMPLETION_PREPARATION_FIXTURES")
	if fixturePath == "" {
		fixturePath = filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "preparation-source-fixtures.json")
	}
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct {
		Cases []struct {
			Name, NativeRoot, SourceRoot, Agent, Provider string
			TeamSupported                                 bool
			DefaultActions                                bool
			RuntimeEnv                                    map[string]string
			Options                                       application.Options
			Expected                                      *application.Result
			Error                                         *struct{ Name, Message string }
		}
	}
	if err = json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	var clients sourceClientView
	raw, err = os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "model-clients-source-fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &clients); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixtures.Cases {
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
			var actions orchestration.ActionPort = fixtureActions{}
			if c.DefaultActions {
				actions = nil
			}
			app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: execution.LaunchContext{CWD: root, InstallRoot: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Env: os.Environ()}, Registry: fixtureRegistry{runtime: c.Agent, provider: c.Provider, team: c.TeamSupported}, ModelClients: clients, Actions: actions, Output: io.Discard, Error: io.Discard})
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			actual, err := app.Team.Orchestrate(context.Background(), c.Options)
			if c.Error != nil {
				if err == nil {
					t.Fatalf("source error %s; native accepted", c.Error.Message)
				}
				if c.Error.Name != "SyntaxError" && err.Error() != c.Error.Message {
					t.Fatalf("error native=%q source=%q", err.Error(), c.Error.Message)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if actual.ExitCode != c.Expected.ExitCode {
				t.Fatalf("exit native=%d source=%d", actual.ExitCode, c.Expected.ExitCode)
			}
			// The retained source has a documented missing tsx persistence dependency.
			// Preserve both observations; storage correctness has its separate real tests.
			delete(actual.Report, "dispatchEvidence")
			delete(c.Expected.Report, "dispatchEvidence")
			var got, want any
			gb, err := text16.Marshal(actual.Report)
			if err != nil {
				t.Fatal(err)
			}
			wb, err := text16.Marshal(c.Expected.Report)
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(gb, &got); err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(wb, &want); err != nil {
				t.Fatal(err)
			}
			got, want = withoutGeneratedAt(got), withoutGeneratedAt(want)
			for _, report := range []any{got, want} {
				if m, ok := report.(map[string]any); ok {
					if ready, ok := m["readiness"].(map[string]any); ok {
						if rows, ok := ready["evidence"].([]any); ok {
							for _, row := range rows {
								if evidence, ok := row.(map[string]any); ok {
									if _, present := evidence["createdAt"]; present {
										evidence["createdAt"] = "<readiness-clock>"
									}
								}
							}
						}
					}
				}
			}
			diffs := []string{}
			differences("report", got, want, &diffs)
			if len(diffs) > 0 {
				t.Fatal(strings.Join(diffs, "\n"))
			}
		})
	}
}
