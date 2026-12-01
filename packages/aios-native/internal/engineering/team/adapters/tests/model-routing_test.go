package adapters_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("TEAM_REAL_ADAPTER_EXECUTABLE") == "1" {
		input, err := io.ReadAll(os.Stdin)
		if err != nil {
			os.Exit(3)
		}
		data, _ := json.Marshal(map[string]any{"args": os.Args[1:], "stdin": string(input)})
		if err := os.WriteFile(os.Getenv("TEAM_REAL_ADAPTER_OBSERVATION"), data, 0600); err != nil {
			os.Exit(4)
		}
		io.WriteString(os.Stdout, `{"schemaVersion":1,"status":"completed","fromRole":"reviewer","toRole":"complete","taskTitle":"Actual routed phase","contextSummary":"Actual owned invocation","findings":["real finite fixture"],"filesTouched":[],"openQuestions":[],"recommendations":[]}`+"\n")
		return
	}
	os.Exit(m.Run())
}

func TestDefaultPhaseRoutingAndModelArgumentsMatchOriginal(t *testing.T) {
	rows := []struct {
		name, worker string
		route        any
		env          map[string]string
	}{
		{"compatible-relay", "claude-code", map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "provider": "claude", "clientId": "claude-code", "modelProtocols": []string{"anthropic"}}, map[string]string{}},
		{"explicit-gemini", "codex-cli", map[string]any{"modelId": "gemini-3-pro", "taskType": "planning", "provider": "gemini", "clientId": "gemini-cli", "explicit": true}, map[string]string{}},
		{"own-worker", "opencode-cli", map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "provider": "claude", "clientId": "claude-code", "modelProtocols": []string{"anthropic"}}, map[string]string{}},
		{"protocol-mismatch", "codex-cli", map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "provider": "claude", "clientId": "claude-code", "modelProtocols": []string{"anthropic"}}, map[string]string{}},
		{"disabled", "codex-cli", map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "clientId": "claude-code", "explicit": true}, map[string]string{"AIOS_MODEL_ROUTER": "0"}},
		{"subagent-default-off", "codex-cli", map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "clientId": "claude-code", "explicit": true}, map[string]string{"AIOS_SUBAGENT_CLIENT": "codex-cli"}},
		{"malformed-route", "codex-cli", map[string]any{"clientId": "claude-code"}, map[string]string{}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			root := t.TempDir()
			for _, key := range []string{"AIOS_MODEL_ROUTER", "AIOS_DISABLE_MODEL_ROUTER", "AIOS_SUBAGENT_CLIENT", "AIOS_MODEL_ROUTER_FORCE"} {
				t.Setenv(key, "")
				if err := os.Unsetenv(key); err != nil {
					t.Fatal(err)
				}
			}
			extra := []string{}
			for key, v := range row.env {
				extra = append(extra, key+"="+v)
			}
			app := defaultApp(t, root, extra...)
			runner := app.Team.Phases.(*phase.Runner)
			job := dag.Job{Launch: dag.Launch{ModelRouting: raw(t, row.route)}}
			client, err := runner.Routing.Client(context.Background(), row.worker, job)
			if err != nil {
				t.Fatal(err)
			}
			input, err := runner.Profiles.Invocation(context.Background(), client, phase.Prepared{System: "system", User: "user"}, job)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if resources, ok := runner.Profiles.(phase.ProfileResources); ok {
					if err := resources.ReleaseInvocation(input); err != nil {
						t.Error(err)
					}
				}
			})
			want := value(t, json.RawMessage(original(t, "model-oracle.mjs", map[string]any{"worker": row.worker, "route": row.route, "env": app.Context.Env})))
			var args []string
			if err := json.Unmarshal(raw(t, want.Get("args")), &args); err != nil {
				t.Fatal(err)
			}
			if client != want.Get("client").Text || !reflect.DeepEqual(append([]string{}, input.ExtraArgs...), args) {
				t.Fatalf("actual default routing/argv: client %s args%q Node %s", client, input.ExtraArgs, raw(t, want))
			}
			retainObservation(t, "routing-"+row.name, map[string]any{"worker": row.worker, "route": row.route, "flags": row.env, "actualClient": client, "actualArgs": input.ExtraArgs, "original": want})
		})
	}
}

func TestDefaultRoutedProfileActuallyLaunchesOwnedExecutable(t *testing.T) {
	root := t.TempDir()
	observation := filepath.Join(root, "observed.json")
	route := map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "clientId": "claude-code", "provider": "claude", "explicit": true}
	want := value(t, json.RawMessage(original(t, "model-oracle.mjs", map[string]any{"worker": "codex-cli", "route": route, "env": map[string]string{}})))
	var expectedArgs []string
	if err := json.Unmarshal(raw(t, want.Get("args")), &expectedArgs); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(root, name), data, 0700); err != nil {
		t.Fatal(err)
	}
	app := defaultApp(t, root, "PATH="+root, "TEAM_REAL_ADAPTER_EXECUTABLE=1", "TEAM_REAL_ADAPTER_OBSERVATION="+observation)
	runner := app.Team.Phases.(*phase.Runner)
	job := dag.Job{Launch: dag.Launch{ModelRouting: []byte(`{"modelId":"claude-sonnet","taskType":"testing","clientId":"claude-code","provider":"claude","explicit":true}`)}}
	client, err := runner.Routing.Client(context.Background(), "codex-cli", job)
	if err != nil || client != "claude-code" {
		t.Fatal(client, err)
	}
	input, err := runner.Profiles.Invocation(context.Background(), client, phase.Prepared{System: "actual system", User: "actual user"}, job)
	if err != nil {
		t.Fatal(err)
	}
	result, err := app.Execution.Invoke(context.Background(), input)
	if err != nil || result.ExitCode != 0 || result.Capture == nil {
		t.Fatal(result, err)
	}
	proof := result.Capture.Proof
	if !proof.OwnedTreeGone || !proof.ReadersJoined || !proof.InputJoined || proof.CleanupError != nil {
		t.Fatal(proof)
	}
	if err := result.Capture.Close(); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(observation)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Args  []string
		Stdin string
	}
	if err := json.Unmarshal(actual, &v); err != nil {
		t.Fatal(err)
	}
	if len(expectedArgs) == 0 || len(v.Args) < len(expectedArgs) || !reflect.DeepEqual(v.Args[:len(expectedArgs)], expectedArgs) {
		t.Fatalf("canonical selected argv never reached child: %s original args=%q", actual, expectedArgs)
	}
	retainObservation(t, "routed-executable", map[string]any{"actualChild": json.RawMessage(actual), "originalModelArguments": want, "termination": proof})
	t.Logf("actual default selected client=%s args=%q ownedTreeGone=%v readersJoined=%v inputJoined=%v", client, v.Args, proof.OwnedTreeGone, proof.ReadersJoined, proof.InputJoined)
	job.ID, job.Role = "actual-default-routed-phase", "reviewer"
	run, err := runner.ExecutePhase(context.Background(), dag.Plan{Title: "Actual routed phase"}, job, dag.Phase{Role: "reviewer"}, nil)
	if err != nil || run.Status != "completed" {
		t.Fatalf("real default runner did not complete: %+v %v", run, err)
	}
	actualPhase, err := os.ReadFile(observation)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(actualPhase, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Args) < len(expectedArgs) || !reflect.DeepEqual(v.Args[:len(expectedArgs)], expectedArgs) {
		t.Fatalf("runner lost canonical model arguments: %s", actualPhase)
	}
	retainObservation(t, "full-routed-phase", map[string]any{"actualChild": json.RawMessage(actualPhase), "run": run, "originalModelArguments": want, "defaultPrompts": true, "nativeCompressionHooks": true})
}

func TestModelRoutingAdapterRetainsCancellation(t *testing.T) {
	port, err := adapters.NewModelRouting(map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	job := dag.Job{Launch: dag.Launch{ModelRouting: []byte(`{"modelId":"claude-sonnet","taskType":"testing"}`)}}
	if _, err := port.Client(ctx, "codex-cli", job); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := port.Arguments(ctx, "claude-code", job); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	job.Launch.ModelRouting = []byte(`{"malformed`)
	if _, err := port.Client(ctx, "codex-cli", job); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation precedence", err)
	}
	if _, err := port.Arguments(ctx, "claude-code", job); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation precedence", err)
	}
}
