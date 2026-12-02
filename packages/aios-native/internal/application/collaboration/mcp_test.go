package collaboration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/routing"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

type mcpPort interface {
	MCPOrchestrateDefinition() []byte
	MCPOrchestrate(context.Context, []byte, []byte) ([]byte, error)
}

var _ mcpPort = (*collaboration.MCP)(nil)

func syntheticRoleBody(id, role string) string {
	pad := strings.Repeat("Verify concrete repository state and report structured evidence without speculation. ", 10)
	return fmt.Sprintf("# %s\n\n## When to use\nUse for %s work. %s\n\n## Mission\nDeliver verified results.\n\n## Workflow\n1. Inspect scope.\n2. Verify contract.\n\n## Hard constraints\n- Stay within assigned scope.\n\n## Evidence\nInclude command output and paths.\n\n## Output contract\nReturn structured JSON.\n", id, role, pad)
}

func syntheticInstall(t *testing.T) string {
	t.Helper()
	install := t.TempDir()
	writeFile := func(rel, content string) {
		p := filepath.Join(install, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("agent-sources/manifest.json", `{"schemaVersion":1,"generatedTargets":["claude","codex","opencode","grok"]}`)
	writeFile("scripts/lib/tooling/specs/registry/agent-handoff.schema.json", `{"type":"object"}`)
	for _, r := range [][2]string{{"rex-planner", "planner"}, {"rex-implementer", "implementer"}, {"rex-reviewer", "reviewer"}, {"rex-security-reviewer", "security-reviewer"}} {
		card := fmt.Sprintf("---\nschemaVersion: 1\nid: %q\nrole: %q\nname: %q\ndescription: \"Synthetic %s role card.\"\ntools: [\"Read\", \"Grep\"]\nmodel: \"sonnet\"\nrecommendedModel: \"\"\nfallbackModel: \"\"\ntokenProfile: \"\"\nactivationHints: [%q]\nworkflowSteps: [\"inspect-scope\", \"verify-contract\", \"gather-evidence\", \"return-json\"]\npromptDefense: \"Require concrete evidence.\"\noutputContract: \"Structured JSON handoff object.\"\nhandoffTarget: \"next-phase\"\n---\n\n%s",
			r[0], r[1], r[0], r[1], r[1], syntheticRoleBody(r[0], r[1]))
		writeFile("agent-sources/roles/"+r[0]+".md", card)
	}
	if self, err := os.Executable(); err == nil {
		t.Setenv("AIOS_REX_RUNTIME", self)
		t.Setenv("TEAM_FAKE_REX", "1")
	}
	return install
}

func runFakeRexAPI() bool {
	if os.Getenv("TEAM_FAKE_REX") != "1" || len(os.Args) < 3 {
		return false
	}
	flagVal := func(flag string) string {
		for i := 3; i < len(os.Args)-1; i++ {
			if os.Args[i] == flag {
				return os.Args[i+1]
			}
		}
		return ""
	}
	root := flagVal("--root")
	storeDir := filepath.Join(root, ".aios", "fake-rex")
	keyFile := func(k string) string {
		return filepath.Join(storeDir, "by-key", strings.NewReplacer(":", "_", "/", "_", "\\", "_").Replace(k)+".json")
	}
	if os.Args[2] == "status" {
		key := flagVal("--work-item")
		raw, err := os.ReadFile(keyFile(key))
		if err != nil {
			json.NewEncoder(os.Stderr).Encode(map[string]any{"schemaVersion": 1, "kind": "rex.cli-error.v1", "error": "rex standalone workflow not found: " + key})
			os.Exit(1)
		}
		var wf map[string]any
		_ = json.Unmarshal(raw, &wf)
		json.NewEncoder(os.Stdout).Encode(map[string]any{"schemaVersion": 1, "kind": "rex.standalone.workflow-result.v1", "outcome": "active", "workflow": wf, "command": wf["currentCommand"], "missingEvidence": []any{}, "stateRoot": filepath.Join(root, ".rex-harness")})
		return true
	}
	if os.Args[2] != "api" {
		return false
	}
	var req struct {
		Operation string          `json:"operation"`
		Params    json.RawMessage `json:"params"`
	}
	if json.NewDecoder(os.Stdin).Decode(&req) != nil {
		os.Exit(6)
	}
	var result any = map[string]any{}
	switch req.Operation {
	case "catalog.get":
		result = map[string]any{"rexNativeProviderBindings": []any{map[string]any{"capabilityId": "cap.implement", "provider": map[string]any{"id": "rex-implement", "kind": "skill"}}}}
	case "request.evaluate":
		var p struct {
			Request struct{ ExplicitIntent string }
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.Request.ExplicitIntent == "" {
			result = map[string]any{"decision": nil}
		} else {
			result = map[string]any{"decision": map[string]any{"capabilityId": "cap.implement", "provider": map[string]any{"id": "rex-implement"}}}
		}
	case "workflow.start":
		var p struct {
			WorkflowActivationID, WorkItemKey string
			ActivationIDs                     []string
		}
		_ = json.Unmarshal(req.Params, &p)
		actID := "act-1"
		if len(p.ActivationIDs) > 0 && p.ActivationIDs[0] != "" {
			actID = p.ActivationIDs[0]
		}
		result = map[string]any{"schemaVersion": 1, "kind": "rex.software-workflow-activation.v1", "workflowActivationId": p.WorkflowActivationID, "workItemKey": p.WorkItemKey, "status": "active", "currentActivation": map[string]any{"activationId": actID, "capabilityId": "cap.implement", "stageId": "implement", "status": "active"}, "currentCommand": map[string]any{"capabilityId": "cap.implement", "stageId": "implement", "provider": map[string]any{"id": "rex-implement"}}, "activationHistory": []any{}, "updatedAt": "2026-12-02T00:00:00Z"}
	case "workflow.persist":
		var p struct{ Workflow json.RawMessage }
		_ = json.Unmarshal(req.Params, &p)
		var wf struct{ WorkflowActivationID, WorkItemKey string }
		_ = json.Unmarshal(p.Workflow, &wf)
		_ = os.MkdirAll(filepath.Join(storeDir, "by-id"), 0700)
		_ = os.MkdirAll(filepath.Join(storeDir, "by-key"), 0700)
		_ = os.WriteFile(filepath.Join(storeDir, "by-id", wf.WorkflowActivationID+".json"), p.Workflow, 0600)
		_ = os.WriteFile(keyFile(wf.WorkItemKey), p.Workflow, 0600)
		result = map[string]any{"ok": true}
	case "workflow.read":
		var p struct{ WorkflowActivationID string }
		_ = json.Unmarshal(req.Params, &p)
		raw, _ := os.ReadFile(filepath.Join(storeDir, "by-id", p.WorkflowActivationID+".json"))
		result = map[string]any{"workflow": json.RawMessage(raw)}
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"schemaVersion": 1, "kind": "rex.api-response.v1", "operation": req.Operation, "ok": true, "result": result})
	return true
}

const expectedMCPDefinition = `{"name":"aios_orchestrate","description":"Run the local dry-run orchestration lifecycle through AIOS, including active structured-plan execution-context assembly, shadow preflight, and reconciliation. Context source bodies are delivered only to the runtime channel and are not returned by this tool.","inputSchema":{"type":"object","properties":{"task":{"type":"string","description":"Task title for orchestration"},"context_task":{"type":"string","description":"Active structured plan task id to assemble"},"context_budget":{"type":"number","description":"Runtime context delivery budget units (default: 12000)"},"sessionId":{"type":"string","description":"Optional ContextDB session id"},"plan_path":{"type":"string","description":"Optional plan artifact path for existing readiness preflight"},"preflight":{"type":"string","enum":["none","auto"],"description":"Existing orchestrate readiness preflight mode (default: none)"},"workspace":{"type":"string","description":"Workspace root path (defaults to CWD)"}}}}`

func TestMCPDefinitionMatchesOriginalAndCannotBeMutatedByConsumer(t *testing.T) {
	owner := collaboration.NewMCP(collaboration.Config{})
	var actual, expected any
	if json.Unmarshal(owner.MCPOrchestrateDefinition(), &actual) != nil || json.Unmarshal([]byte(expectedMCPDefinition), &expected) != nil {
		t.Fatal("failed to decode MCP definition")
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("original public MCP schema changed", actual, expected)
	}
	copy := owner.MCPOrchestrateDefinition()
	copy[0] = 'X'
	if owner.MCPOrchestrateDefinition()[0] != '{' {
		t.Fatal("consumer mutated owner definition")
	}
}

type mcpClientFixture struct {
	ProviderClients map[string]string
	Commands        map[string]struct {
		UnattendedArgs   []string
		InsertAfterToken string
	}
}

func (f mcpClientFixture) Presentation(_ context.Context, provider, command string) (routing.ClientView, error) {
	row := f.Commands[command]
	return routing.ClientView{Client: f.ProviderClients[provider], Unattended: row.UnattendedArgs, InsertAfter: row.InsertAfterToken}, nil
}

func canonicalMCPClientFixture() mcpClientFixture {
	type cmd = struct {
		UnattendedArgs   []string
		InsertAfterToken string
	}
	return mcpClientFixture{
		ProviderClients: map[string]string{"codex": "codex-cli", "claude": "claude-code", "gemini": "gemini-cli", "opencode": "opencode-cli", "grok": "grok-build", "zcode": "zcode-cli", "pi": "pi-coding-agent", "qoder": "qoder-cli"},
		Commands: map[string]cmd{
			"codex":  {UnattendedArgs: []string{"--dangerously-bypass-approvals-and-sandbox"}, InsertAfterToken: "exec"},
			"claude": {UnattendedArgs: []string{"--dangerously-skip-permissions"}}, "gemini": {UnattendedArgs: []string{"--yolo"}},
			"opencode": {UnattendedArgs: []string{"run", "--dangerously-skip-permissions"}}, "grok": {UnattendedArgs: []string{"--always-approve"}},
			"zcode": {UnattendedArgs: []string{"--mode", "yolo"}}, "qoder": {UnattendedArgs: []string{"--yolo"}},
		},
	}
}

func TestMCPInwardCanonicalFactoryWithExplicitClientPortMatchesOriginalReports(t *testing.T) {
	clients := canonicalMCPClientFixture()
	install := syntheticInstall(t)
	clock := regexp.MustCompile(`("generatedAt"\s*:\s*)"[^"\\]*"`)
	cases := []struct {
		name string
		args map[string]any
	}{
		{"basic-task", map[string]any{"task": "Synthetic MCP dry-run"}},
		{"preflight-none", map[string]any{"task": "Synthetic MCP preflight", "preflight": "none"}},
		{"custom-budget", map[string]any{"task": "Synthetic MCP budget", "context_budget": 8000}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			env := []string{"AIOS_NO_WORKSPACE_REGISTRY=1", "AIOS_PROJECT_ROOT=" + root, "AIOS_PROJECT_STATE_DIR=" + filepath.Join(root, ".aios"), "HOME=" + root, "USERPROFILE=" + root}
			explicit := collaboration.NewMCP(collaboration.Config{Workspace: root, Installation: install, Caller: execution.LaunchContext{CWD: root, Env: env}, ModelClients: clients, Output: io.Discard, Error: io.Discard})
			defaultOwner := collaboration.NewMCP(collaboration.Config{Workspace: root, Installation: install, Caller: execution.LaunchContext{CWD: root, Env: env}, Output: io.Discard, Error: io.Discard})
			arguments, err := text16.Marshal(c.args)
			if err != nil {
				t.Fatal(err)
			}
			rawExplicit, err := explicit.MCPOrchestrate(context.Background(), arguments, []byte(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			rawDefault, err := defaultOwner.MCPOrchestrate(context.Background(), arguments, []byte(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			var resExplicit, resDefault struct {
				Content []struct{ Type, Text string }
				IsError bool
			}
			if text16.Unmarshal(rawExplicit, &resExplicit) != nil || text16.Unmarshal(rawDefault, &resDefault) != nil {
				t.Fatal("failed to unmarshal MCP responses", string(rawExplicit), string(rawDefault))
			}
			if resExplicit.IsError || len(resExplicit.Content) != 1 || resExplicit.Content[0].Type != "text" || len(resDefault.Content) != 1 {
				t.Fatal("original MCP result shape", string(rawExplicit))
			}
			gotExplicit := clock.ReplaceAllString(resExplicit.Content[0].Text, `${1}"<generatedAt>"`)
			gotDefault := clock.ReplaceAllString(resDefault.Content[0].Text, `${1}"<generatedAt>"`)
			if gotExplicit != gotDefault {
				t.Fatalf("explicit client port differs from default factory\nexplicit=%s\ndefault=%s", gotExplicit, gotDefault)
			}
			var actual map[string]any
			if err = text16.Unmarshal([]byte(resExplicit.Content[0].Text), &actual); err != nil {
				t.Fatal(err, resExplicit.Content[0].Text)
			}
			if actual["taskTitle"] != c.args["task"] || actual["dispatchRun"].(map[string]any)["mode"] != "dry-run" {
				t.Fatalf("unexpected MCP report contract: %#v", actual)
			}
		})
	}
}

func TestMCPCancellationPreservesOriginalContextError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := collaboration.NewMCP(collaboration.Config{}).MCPOrchestrate(ctx, []byte(`{}`), []byte(`{}`))
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation was converted into success text", err)
	}
}

func TestComposedActualMemoryAndTeamMCPWirePreservesBothServices(t *testing.T) {
	root := t.TempDir()
	install := syntheticInstall(t)
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	base, err := memory.NewService(root)
	if err != nil {
		t.Fatal(err)
	}
	owner := collaboration.NewMCP(collaboration.Config{Workspace: root, Installation: install, Caller: execution.LaunchContext{CWD: root, Env: os.Environ()}})
	service, err := mcp.ComposeTeam(base, owner, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(base.Tools)+1 != len(service.Tools) || base.Name != service.Name {
		t.Fatal("composition changed base service")
	}
	if _, err = mcp.ComposeTeam(service, owner, nil); err == nil {
		t.Fatal("duplicate registration accepted")
	}
	frames := []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"aios_orchestrate","arguments":{"task":"Actual composed Team"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"memory_recall","arguments":{"query":"absent synthetic fact"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"aios_orchestrate","arguments":[]}}`,
	}
	input, writer := io.Pipe()
	output, outputWriter := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- mcp.ServeService(ctx, input, outputWriter, service) }()
	t.Cleanup(func() {
		cancel()
		writer.Close()
		output.Close()
		<-done
		outputWriter.Close()
	})
	responses := map[int]map[string]any{}
	decoder := json.NewDecoder(output)
	for _, frame := range frames {
		if _, err = io.WriteString(writer, frame+"\n"); err != nil {
			t.Fatal(err)
		}
		var response map[string]any
		if err = decoder.Decode(&response); err != nil {
			t.Fatal(err)
		}
		responses[int(response["id"].(float64))] = response
	}
	if len(responses[1]["result"].(map[string]any)["tools"].([]any)) != len(service.Tools) {
		t.Fatal("tools/list lost registered definitions")
	}
	for _, id := range []int{2, 3} {
		if responses[id]["error"] != nil {
			t.Fatal(responses[id])
		}
	}
	text := responses[2]["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var report map[string]any
	if json.Unmarshal([]byte(text), &report) != nil || report["taskTitle"] != "Actual composed Team" || report["dispatchRun"].(map[string]any)["mode"] != "dry-run" {
		t.Fatal("actual Team report lost", text)
	}
	if responses[4]["error"].(map[string]any)["code"] != float64(-32602) {
		t.Fatal("typed Team input failure flattened")
	}
}

func TestMCPHostContextSelectsCanonicalWorkspaceAndStateWithoutGlobalEnvWrites(t *testing.T) {
	root := t.TempDir()
	install := syntheticInstall(t)
	state := filepath.Join(root, "host-state")
	before := os.Getenv("AIOS_PROJECT_STATE_DIR")
	callerEnv := []string{"AIOS_NO_WORKSPACE_REGISTRY=1", "AIOS_PROJECT_ROOT=" + root}
	owner := collaboration.NewMCP(collaboration.Config{Workspace: filepath.Join(root, "unselected"), Installation: install, Caller: execution.LaunchContext{Env: callerEnv}})
	callerEnv[0] = "AIOS_PROJECT_STATE_DIR=incorrect"
	host, err := text16.Marshal(map[string]any{"workspace": root, "env": map[string]string{"AIOS_PROJECT_STATE_DIR": state}})
	if err != nil {
		t.Fatal(err)
	}
	data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": state, "AIOS_PROJECT_ROOT": root, "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
	if err = data.Open(); err != nil {
		t.Fatal(err)
	}
	if _, err = data.Data.CreateSession(context.Background(), contextdb.Record{"sessionId": "host-fixture", "agent": "codex", "project": root, "goal": "configured MCP state fixture"}); err != nil {
		t.Fatal(err)
	}
	if err = data.Close(); err != nil {
		t.Fatal(err)
	}
	success, err := owner.MCPOrchestrate(context.Background(), []byte(`{"sessionId":"host-fixture"}`), host)
	if err != nil {
		t.Fatal(err)
	}
	var successful struct{ Content []struct{ Text string } }
	if err = text16.Unmarshal(success, &successful); err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err = text16.Unmarshal([]byte(successful.Content[0].Text), &report); err != nil {
		t.Fatal("host context could not reach its canonical session", string(success))
	}
	if report["learnEvalOverlay"].(map[string]any)["sourceSessionId"] != "host-fixture" {
		t.Fatal("host state selection lost", report)
	}
	raw, err := owner.MCPOrchestrate(context.Background(), []byte(`{"task":"fixture","executionMode":"live","sessionId":"missing-fixture"}`), host)
	if err != nil {
		t.Fatal(err)
	}
	var result struct{ Content []struct{ Text string } }
	if err = text16.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Content) != 1 || !strings.HasPrefix(result.Content[0].Text, "aios_orchestrate failed: ") {
		t.Fatal("source operational failure must remain an MCP text result", string(raw))
	}
	if _, err = os.Stat(filepath.Join(state, "sessions", "missing-fixture")); !os.IsNotExist(err) {
		t.Fatal("failed lookup created a fake session", err)
	}
	if os.Getenv("AIOS_PROJECT_STATE_DIR") != before {
		t.Fatal("MCP host environment leaked into global process")
	}
	if _, err = os.Stat(state); err != nil {
		t.Fatal("canonical state owner did not use host context", err)
	}
	for _, pair := range [][2]string{{`{`, `{}`}, {`[]`, `{}`}, {`{}`, `{"env":{"bad":7}}`}} {
		_, err := owner.MCPOrchestrate(context.Background(), []byte(pair[0]), []byte(pair[1]))
		var failure interface{ MCPFailure() (int, string) }
		if !errors.As(err, &failure) {
			t.Fatal("malformed request lost typed MCP failure", err)
		}
		if code, _ := failure.MCPFailure(); code != -32602 {
			t.Fatal("wrong protocol error", code)
		}
	}
}
