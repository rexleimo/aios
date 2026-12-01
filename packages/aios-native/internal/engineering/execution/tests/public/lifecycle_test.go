package execution_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	memorystore "github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestEXEC_A20_ContextProjectionNullAndCorruption(t *testing.T) {
	s := newScenario(t, "plain")
	data, err := contextstore.Open(contextstore.Config{Workspace: s.workspace})
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	metaFile := filepath.Join(data.WorkspacePath(), "meta.json")
	if err := os.MkdirAll(filepath.Dir(metaFile), 0700); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"null", "[]", "{}"} {
		if err := os.WriteFile(metaFile, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		created, err := data.InitializeWorkspace(context.Background())
		if err != nil || created {
			t.Fatalf("valid JSON %s was re-scaffolded: %v %v", raw, created, err)
		}
	}
	if err := os.WriteFile(metaFile, []byte("broken{"), 0600); err != nil {
		t.Fatal(err)
	}
	created, err := data.InitializeWorkspace(context.Background())
	if err != nil || !created {
		t.Fatalf("corrupt workspace meta did not re-scaffold: %v %v", created, err)
	}
	meta, err := data.WorkspaceMeta()
	if err != nil || meta.(map[string]any)["projectName"] != "aios" {
		t.Fatalf("wrong metadata: %v %v", meta, err)
	}
}
func TestEXEC_A20_TouchedFilesAndContinuityHandoffRemainProjections(t *testing.T) {
	s := newScenario(t, "plain")
	response := "Updated `scripts/run.mjs:12:3` and docs/plan.md. `.aios/context-db/sessions/private/state.json` https://example.test/file.go"
	files := contextstore.TouchedFiles(s.workspace, s.caller, response)
	if !reflect.DeepEqual(files, []string{"scripts/run.mjs", "docs/plan.md"}) {
		t.Fatalf("path projection mismatch: %v", files)
	}
	s.set("EXEC_FIXTURE_STDOUT", response)
	executor, _, _, _ := makeExecutor(t, s, &policyPort{view: turn.WorkflowView{Disposition: "direct"}})
	o := defaults(s)
	o.Continuity = false
	result, err := executor.Run(context.Background(), turn.TurnInput{Options: o, Caller: s.launch()})
	if err != nil || result.ExitCode != 0 {
		t.Fatalf("turn %+v %v", result, err)
	}
	rows := sessionRows(t, s, "handoff.json")
	if len(rows) != 1 {
		t.Fatal("one handoff required")
	}
	actual := rows[0]["touchedFiles"].([]any)
	if len(actual) != 2 || actual[0] != "scripts/run.mjs" {
		t.Fatalf("handoff lost touched paths: %v", actual)
	}
}
func TestEXEC_A18_MemoDuplicateAndFailedTurnRemainGoverned(t *testing.T) {
	s := newScenario(t, "plain")
	owner := adapters.Memo{Workspace: s.workspace, Env: envForMemo(s.env)}
	o := defaults(s)
	o.Session = "synthetic-session"
	o.CheckpointStatus = "blocked"
	request := turn.MemoRequest{Options: o, Output: "Updated scripts/file.go <!--memory: verified=yes, conclusion=measured fact -->", ResponseTurnID: "response-fixed", PromptTurnID: "prompt-fixed"}
	for i := 0; i < 2; i++ {
		if err := owner.Record(context.Background(), request); err != nil {
			t.Fatal(err)
		}
	}
	data, err := memorystore.Open(memorystore.Config{Workspace: s.workspace, Env: envForMemo(s.env)})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := data.Collect(context.Background(), "file", "default")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["scope"] != "agent_private" {
		t.Fatalf("failed/duplicate memory changed: %v", rows)
	}
	if !strings.Contains(rows[0]["text"].(string), "Outcome: failed") {
		t.Fatal("checkpoint blocked status did not preserve failed outcome")
	}
}
func TestEXEC_A21_BootstrapIgnoresHiddenPendingAndHonorsDisable(t *testing.T) {
	s := newScenario(t, "plain")
	pending := filepath.Join(s.workspace, ".aios/tasks/pending")
	if err := os.MkdirAll(pending, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, ".hidden"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	tooling := lifecycle.Tooling{Env: envForMemo(s.env)}
	message, err := tooling.Bootstrap(context.Background(), defaults(s))
	if err != nil || message == "" {
		t.Fatalf("hidden pending entry prevented source bootstrap: %q %v", message, err)
	}
	message, err = tooling.Bootstrap(context.Background(), defaults(s))
	if err != nil || message != "" {
		t.Fatal("bootstrap duplicated current task")
	}
	s2 := newScenario(t, "plain")
	env := envForMemo(s2.env)
	env["AIOS_BOOTSTRAP_AUTO"] = "OFF"
	message, err = (lifecycle.Tooling{Env: env}).Bootstrap(context.Background(), defaults(s2))
	if err != nil || message != "" {
		t.Fatal("disabled bootstrap wrote task")
	}
	if _, err := os.Stat(filepath.Join(s2.workspace, ".aios/tasks")); !os.IsNotExist(err) {
		t.Fatal("disabled bootstrap created tasks")
	}
}
func envForMemo(values []string) map[string]string {
	result := map[string]string{}
	for _, pair := range values {
		if key, value, ok := strings.Cut(pair, "="); ok {
			result[key] = value
		}
	}
	return result
}
