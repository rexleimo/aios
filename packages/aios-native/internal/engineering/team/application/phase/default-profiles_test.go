package phase_test

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type profilePrompt struct{}

func (profilePrompt) Build(context.Context, dag.Plan, dag.Job, dag.Phase, []dag.Run, *operations.Binding) (phase.Prepared, error) {
	return phase.Prepared{System: "SYSTEM", User: "USER"}, nil
}

type profileCompression struct{}

func (profileCompression) Compress(context.Context, turn.CompressionRequest) (turn.CompressionResult, error) {
	return turn.CompressionResult{}, nil
}
func (profileCompression) RecordUncontrolled(context.Context, turn.CompressionRequest, error) error {
	return nil
}

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("TEAM_PROFILE_FIXTURE") == "1" {
		input, err := io.ReadAll(os.Stdin)
		if err != nil {
			os.Exit(3)
		}
		observation := map[string]any{"args": os.Args[1:], "stdin": string(input)}
		raw, _ := json.Marshal(observation)
		if os.WriteFile(os.Getenv("TEAM_PROFILE_OBSERVATION"), raw, 0600) != nil {
			os.Exit(4)
		}
		for i, arg := range os.Args[1:] {
			if arg == "--output-last-message" && i+2 < len(os.Args) {
				if os.WriteFile(os.Args[i+2], []byte(`{"status":"completed","findings":["last-message"]}`), 0600) != nil {
					os.Exit(5)
				}
			}
		}
		io.WriteString(os.Stdout, `{"status":"completed","findings":["stdout"]}`+"\n")
		return
	}
	os.Exit(m.Run())
}

// Every row crosses the actual default factory, canonical profile, executable
// resolution and owned child capture.
func TestDefaultFactoryEightProfilesLaunchOriginalArgvAndInput(t *testing.T) {
	const systemPrompt = "SYSTEM Unicode\u2028\u2029"
	const userPrompt = "USER request"
	const fullPrompt = systemPrompt + "\n\n## New User Request\n" + userPrompt
	rows := []struct {
		clientID string
		args     []string
		stdin    string
	}{
		{
			clientID: "claude-code",
			args:     []string{"--dangerously-skip-permissions", "--print", "--append-system-prompt", systemPrompt, userPrompt},
			stdin:    "",
		},
		{
			clientID: "gemini-cli",
			args:     []string{"--yolo", "-p", fullPrompt},
			stdin:    "",
		},
		{
			clientID: "opencode-cli",
			args:     []string{"run", "--agent", "aios-build", fullPrompt},
			stdin:    "",
		},
		{
			clientID: "codex-cli",
			args:     []string{"exec", "--dangerously-bypass-approvals-and-sandbox", "-c", "mcp_servers={}", "-c", "features.rmcp_client=false", "--output-schema", "<SCHEMA>", "--output-last-message", "<LAST>", "--color", "never", "-"},
			stdin:    fullPrompt,
		},
		{
			clientID: "grok-build",
			args:     []string{"--always-approve", "-p", fullPrompt},
			stdin:    "",
		},
		{
			clientID: "pi-coding-agent",
			args:     []string{"-p", fullPrompt},
			stdin:    "",
		},
		{
			clientID: "zcode-cli",
			args:     []string{"--mode", "yolo", "-p", fullPrompt},
			stdin:    "",
		},
		{
			clientID: "qoder-cli",
			args:     []string{"--yolo", "-p", fullPrompt},
			stdin:    "",
		},
	}
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		t.Run(row.clientID, func(t *testing.T) {
			root := t.TempDir()
			install := filepath.Join(root, "install")
			schemaPath := filepath.Join(install, "scripts", "lib", "tooling", "specs", "registry", "agent-handoff.schema.json")
			if err := os.MkdirAll(filepath.Dir(schemaPath), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(schemaPath, []byte(`{"type":"object"}`), 0600); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
				t.Setenv(key, root)
			}
			t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
			provider, _, err := (clients.Catalogue{}).Runtime(context.Background(), row.clientID)
			if err != nil {
				t.Fatal(err)
			}
			name := provider
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			if err = os.WriteFile(filepath.Join(root, name), body, 0700); err != nil {
				t.Fatal(err)
			}
			observation := filepath.Join(root, "observation.json")
			// Replace existing keys so Windows's first-match environment semantics
			// cannot accidentally resolve a real client installed on the machine.
			filtered := []string{}
			for _, pair := range os.Environ() {
				k, _, _ := strings.Cut(pair, "=")
				if !strings.EqualFold(k, "PATH") {
					filtered = append(filtered, pair)
				}
			}
			env := append(filtered, "PATH="+root, "TEAM_PROFILE_FIXTURE=1", "TEAM_PROFILE_OBSERVATION="+observation, "AIOS_OPENCODE_CLI_GENERATION=2")
			app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: install, Caller: execution.LaunchContext{CWD: root, Env: env}})
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			runner, ok := app.Team.Phases.(*phase.Runner)
			if !ok || runner.Profiles == nil {
				t.Fatal("default profiles unbound")
			}
			in, err := runner.Profiles.Invocation(context.Background(), row.clientID, phase.Prepared{System: systemPrompt, User: userPrompt}, dag.Job{})
			if err != nil {
				t.Fatal(err)
			}
			resources := runner.Profiles.(phase.ProfileResources)
			defer resources.ReleaseInvocation(in)
			result, err := app.Execution.Invoke(context.Background(), in)
			if err != nil || result.ExitCode != 0 || result.Capture == nil {
				t.Fatal(result, err)
			}
			proof := result.Capture.Proof
			if !proof.OwnedTreeGone || !proof.ReadersJoined || !proof.InputJoined || proof.State != "exited-clean" {
				t.Fatal(proof)
			}
			if err = result.Capture.Close(); err != nil {
				t.Fatal(err)
			}
			var actual struct {
				Args  []string
				Stdin string
			}
			raw, err := os.ReadFile(observation)
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(raw, &actual); err != nil {
				t.Fatal(err)
			}
			want := append([]string{}, row.args...)
			for i, arg := range want {
				if arg == "<SCHEMA>" {
					want[i] = in.Profile.CodexOutput.SchemaPath
				}
				if arg == "<LAST>" {
					want[i] = in.Profile.CodexOutput.LastMessagePath
				}
			}
			if !reflect.DeepEqual(actual.Args, want) {
				t.Fatalf("actual argv=%q want=%q", actual.Args, want)
			}
			if actual.Stdin != row.stdin {
				t.Fatalf("stdin=%q want=%q", actual.Stdin, row.stdin)
			}
			if last := in.Profile.CodexOutput.LastMessagePath; last != "" {
				if _, err = os.Stat(last); err != nil {
					t.Fatal(err)
				}
				if err = resources.ReleaseInvocation(in); err != nil {
					t.Fatal(err)
				}
				if _, err = os.Stat(filepath.Dir(last)); !os.IsNotExist(err) {
					t.Fatal("profile resource remains", err)
				}
				// Only prompt/compression inputs are fixture-supplied. Default profile,
				// actual Invocation, raw stdout, last-message and cleanup stay real.
				copyRunner := *runner
				copyRunner.Authority = nil
				copyRunner.Prompts = profilePrompt{}
				copyRunner.Compression = profileCompression{}
				run, e := copyRunner.ExecutePhase(context.Background(), dag.Plan{}, dag.Job{ID: "profile-output", Role: "reviewer"}, dag.Phase{Role: "reviewer"}, nil)
				if e != nil || !strings.Contains(run.Output.Raw, "last-message") {
					t.Fatal(run, e)
				}
				raw, e = os.ReadFile(observation)
				if e != nil {
					t.Fatal(e)
				}
				if e = json.Unmarshal(raw, &actual); e != nil {
					t.Fatal(e)
				}
				for i, arg := range actual.Args {
					if arg == "--output-last-message" {
						if _, e = os.Stat(filepath.Dir(actual.Args[i+1])); !os.IsNotExist(e) {
							t.Fatal("phase did not release profile files", e)
						}
					}
				}
			}
		})
	}
}
