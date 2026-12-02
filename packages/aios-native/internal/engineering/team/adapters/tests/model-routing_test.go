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

func runFakeRexAPI() bool {
	if os.Getenv("TEAM_FAKE_REX") != "1" || len(os.Args) < 3 {
		return false
	}
	if os.Args[2] == "status" {
		key := ""
		for i := 3; i < len(os.Args)-1; i++ {
			if os.Args[i] == "--work-item" {
				key = os.Args[i+1]
			}
		}
		json.NewEncoder(os.Stderr).Encode(map[string]any{
			"schemaVersion": 1,
			"kind":          "rex.cli-error.v1",
			"error":         "rex standalone workflow not found: " + key,
		})
		os.Exit(1)
	}
	if os.Args[2] != "api" {
		return false
	}
	var req struct {
		Operation string          `json:"operation"`
		Params    json.RawMessage `json:"params"`
	}
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		os.Exit(6)
	}
	var result any
	switch req.Operation {
	case "catalog.get":
		result = map[string]any{
			"rexNativeProviderBindings": []any{
				map[string]any{"capabilityId": "cap.implement", "provider": map[string]any{"id": "rex-implement", "kind": "skill"}},
			},
		}
	case "request.evaluate":
		var p struct {
			Request struct {
				ExplicitIntent string `json:"explicitIntent"`
			} `json:"request"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.Request.ExplicitIntent == "" {
			result = map[string]any{"decision": nil}
		} else {
			result = map[string]any{
				"decision": map[string]any{
					"capabilityId": "cap.implement",
					"provider":     map[string]any{"id": "rex-implement"},
				},
			}
		}
	case "activation.start":
		result = map[string]any{
			"activationId": "act-synthetic-1",
			"capabilityId": "cap.implement",
			"stageId":      "implement",
			"status":       "active",
		}
	case "activation.command":
		result = map[string]any{
			"capabilityId": "cap.implement",
			"stageId":      "implement",
			"provider":     map[string]any{"id": "rex-implement"},
		}
	default:
		result = map[string]any{}
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{
		"schemaVersion": 1,
		"kind":          "rex.api-response.v1",
		"operation":     req.Operation,
		"ok":            true,
		"result":        result,
	})
	return true
}

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if runFakeRexAPI() {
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
		wantClient   string
		wantArgs     []string
	}{
		{
			name:       "compatible-relay",
			worker:     "claude-code",
			route:      map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "provider": "claude", "clientId": "claude-code", "modelProtocols": []string{"anthropic"}},
			env:        map[string]string{},
			wantClient: "claude-code",
			wantArgs:   []string{},
		},
		{
			name:       "explicit-gemini",
			worker:     "codex-cli",
			route:      map[string]any{"modelId": "gemini-3-pro", "taskType": "planning", "provider": "gemini", "clientId": "gemini-cli", "explicit": true},
			env:        map[string]string{},
			wantClient: "gemini-cli",
			wantArgs:   []string{"-m", "gemini-3-pro"},
		},
		{
			name:       "own-worker",
			worker:     "opencode-cli",
			route:      map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "provider": "claude", "clientId": "claude-code", "modelProtocols": []string{"anthropic"}},
			env:        map[string]string{},
			wantClient: "opencode-cli",
			wantArgs:   []string{},
		},
		{
			name:       "protocol-mismatch",
			worker:     "codex-cli",
			route:      map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "provider": "claude", "clientId": "claude-code", "modelProtocols": []string{"anthropic"}},
			env:        map[string]string{},
			wantClient: "codex-cli",
			wantArgs:   []string{},
		},
		{
			name:       "disabled",
			worker:     "codex-cli",
			route:      map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "clientId": "claude-code", "explicit": true},
			env:        map[string]string{"AIOS_MODEL_ROUTER": "0"},
			wantClient: "codex-cli",
			wantArgs:   []string{},
		},
		{
			name:       "subagent-default-off",
			worker:     "codex-cli",
			route:      map[string]any{"modelId": "claude-sonnet", "taskType": "testing", "clientId": "claude-code", "explicit": true},
			env:        map[string]string{"AIOS_SUBAGENT_CLIENT": "codex-cli"},
			wantClient: "codex-cli",
			wantArgs:   []string{},
		},
		{
			name:       "malformed-route",
			worker:     "codex-cli",
			route:      map[string]any{"clientId": "claude-code"},
			env:        map[string]string{},
			wantClient: "codex-cli",
			wantArgs:   []string{},
		},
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
			gotArgs := append([]string{}, input.ExtraArgs...)
			if client != row.wantClient || !reflect.DeepEqual(gotArgs, row.wantArgs) {
				t.Fatalf("routing/argv mismatch: got client=%q args=%q, want client=%q args=%q", client, gotArgs, row.wantClient, row.wantArgs)
			}
		})
	}
}

func TestDefaultRoutedProfileActuallyLaunchesOwnedExecutable(t *testing.T) {
	root := t.TempDir()
	observation := filepath.Join(root, "observed.json")
	expectedArgs := []string{"--model", "claude-sonnet-4-6"}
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
	if len(v.Args) < len(expectedArgs) || !reflect.DeepEqual(v.Args[:len(expectedArgs)], expectedArgs) {
		t.Fatalf("canonical selected argv never reached child: %s expected prefix=%q", actual, expectedArgs)
	}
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
