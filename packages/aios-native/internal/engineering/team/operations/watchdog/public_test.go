package watchdog_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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
)

func copyFiles(t *testing.T, source, target string) {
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
func equalJSON(t *testing.T, actual, expected j.Value) {
	t.Helper()
	got, err := j.Stringify(actual, 0)
	if err != nil {
		t.Fatal(err)
	}
	want, err := j.Stringify(expected, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("native=%s\nsource=%s", got, want)
	}
}

func TestActualWatchdogCanonicalFilesystemAndPublicSDKAgainstOriginal(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("TEAM_COMPLETION_WATCHDOG_FIXTURES"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			root := t.TempDir()
			copyFiles(t, row.Get("nativeRoot").Text, root)
			for _, file := range row.Get("fileTimes").Items {
				stamp := time.UnixMilli(int64(file.Get("mtimeMs").Num))
				if err := os.Chtimes(filepath.Join(root, file.Get("path").Text), stamp, stamp); err != nil {
					t.Fatal(err)
				}
			}
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
			defer data.Close()
			at := time.UnixMilli(int64(row.Get("nowMs").Num))
			calls := 0
			owner := &views.Operations{Context: data, Now: func() time.Time { return at }, WatchdogObservations: func(ctx context.Context, request j.Value) (j.Value, error) {
				calls++
				equalJSON(t, request.Get("workerPids"), row.Get("expectedSignals").Get("workerPids"))
				return row.Get("externalFactsOnly"), nil
			}}
			options := row.Get("options")
			if options.Get("workspaceRoot").Truthy() {
				options.Set("workspaceRoot", j.Str(filepath.Join(root, options.Get("workspaceRoot").Text)))
			}
			for _, op := range []string{"team-watchdog-signals", "team-watchdog-state"} {
				request, _ := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str(op)), j.Field("inputs", options)), 0)
				var output bytes.Buffer
				if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
					t.Fatal(err)
				}
				actual, err := j.Parse(output.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				expected := row.Get("expectedState")
				if op == "team-watchdog-signals" {
					expected = row.Get("expectedSignals")
				}
				equalJSON(t, actual, expected)
			}
			if calls != 2 {
				t.Fatal("observations not reached through actual public SDK", calls)
			}
			originalOptions := row.Get("options")
			if !originalOptions.Get("provider").Truthy() && !originalOptions.Get("workspaceRoot").Truthy() && originalOptions.Get("workers").Kind != j.Object {
				args := []string{"watchdog"}
				if session := originalOptions.Get("sessionId"); session.Truthy() {
					args = append(args, "--session", session.Text)
				}
				if originalOptions.Get("json").Bool {
					args = append(args, "--json")
				}
				var output bytes.Buffer
				err := cli.Run(context.Background(), "team", args, bytes.NewReader(nil), cli.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Output: &output, Application: team.Application{Operations: owner}})
				exit := 0
				var status interface{ ExitCode() int }
				if err != nil {
					if !errors.As(err, &status) {
						t.Fatal(err)
					}
					exit = status.ExitCode()
				}
				if exit != int(row.Get("expectedResult").Get("exitCode").Num) || output.String() != row.Get("stdout").Text {
					t.Fatal("original watchdog CLI exit/output changed", exit, output.String(), row.Get("stdout").Text)
				}
			}
		})
	}
}

type providerRegistry struct{ choices []string }

func (r providerRegistry) Provider(_ context.Context, name string) (views.ProviderInfo, error) {
	for _, choice := range r.choices {
		if choice == name {
			return views.ProviderInfo{Agent: name, TeamSupported: true, Choices: r.choices}, nil
		}
	}
	return views.ProviderInfo{Choices: r.choices}, nil
}
func (r providerRegistry) FromRuntime(_ context.Context, name string) (string, bool, error) {
	return name, true, nil
}
func TestWatchdogOriginalCLIParserAndCanonicalRegistryErrors(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("TEAM_COMPLETION_WATCHDOG_FIXTURES"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	registry := providerRegistry{}
	for _, choice := range fixture.Get("choices").Items {
		registry.choices = append(registry.choices, choice.Text)
	}
	for index, row := range fixture.Get("parsers").Items {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			args := []string{}
			for _, arg := range row.Get("args").Items {
				args = append(args, arg.Text)
			}
			actual, help, err := cli.ParseWatchdog(args)
			if err == nil && actual.Get("providerExplicit").Bool {
				err = (&views.Operations{Registry: registry}).ValidateProvider(context.Background(), actual.Get("provider").Text)
			}
			if expected := row.Get("error"); expected.Truthy() {
				if err == nil || err.Error() != expected.Text {
					t.Fatal("original parser error changed", err, expected.Text)
				}
				return
			}
			if err != nil || help != row.Get("help").Bool {
				t.Fatal(err, help, row.Get("help"))
			}
			projected := j.Obj()
			for _, field := range fixture.Get("fields").Items {
				projected.Set(field.Text, actual.Get(field.Text))
			}
			equalJSON(t, projected, row.Get("expected"))
		})
	}
}
