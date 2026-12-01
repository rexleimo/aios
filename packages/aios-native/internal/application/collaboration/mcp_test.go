package collaboration_test

import (
	"context"
	"encoding/json"
	"errors"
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

func mcpFixture(t *testing.T) struct {
	Definition json.RawMessage
	Cases      []struct {
		Name     string
		Args     map[string]any
		Expected struct{ Content []struct{ Type, Text string } }
	}
} {
	t.Helper()
	var fixture struct {
		Definition json.RawMessage
		Cases      []struct {
			Name     string
			Args     map[string]any
			Expected struct{ Content []struct{ Type, Text string } }
		}
	}
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "mcp-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = text16.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}
func TestMCPDefinitionMatchesOriginalAndCannotBeMutatedByConsumer(t *testing.T) {
	fixture := mcpFixture(t)
	owner := collaboration.NewMCP(collaboration.Config{})
	var actual, expected any
	if err := json.Unmarshal(owner.MCPOrchestrateDefinition(), &actual); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(fixture.Definition, &expected); err != nil {
		t.Fatal(err)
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
func removeMCPClocks(value any) {
	switch v := value.(type) {
	case map[string]any:
		delete(v, "generatedAt")
		for _, item := range v {
			removeMCPClocks(item)
		}
	case []any:
		for _, item := range v {
			removeMCPClocks(item)
		}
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
func TestMCPInwardCanonicalFactoryWithExplicitClientPortMatchesOriginalReports(t *testing.T) {
	var clients mcpClientFixture
	fixture, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "model-clients-source-fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = text16.Unmarshal(fixture, &clients); err != nil {
		t.Fatal(err)
	}
	for _, c := range mcpFixture(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			root := t.TempDir()
			env := []string{"AIOS_NO_WORKSPACE_REGISTRY=1", "AIOS_PROJECT_ROOT=" + root, "AIOS_PROJECT_STATE_DIR=" + filepath.Join(root, ".aios"), "HOME=" + root, "USERPROFILE=" + root}
			owner := collaboration.NewMCP(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: execution.LaunchContext{CWD: root, Env: env}, ModelClients: clients, Output: io.Discard, Error: io.Discard})
			arguments, err := text16.Marshal(c.Args)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := owner.MCPOrchestrate(context.Background(), arguments, []byte(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Content []struct{ Type, Text string }
				IsError bool
			}
			if err = text16.Unmarshal(raw, &result); err != nil {
				t.Fatal(err)
			}
			if result.IsError || len(result.Content) != 1 || result.Content[0].Type != "text" {
				t.Fatal("original MCP result shape", string(raw))
			}
			var actual, expected any
			if err = text16.Unmarshal([]byte(result.Content[0].Text), &actual); err != nil {
				t.Fatal(err, result.Content[0].Text)
			}
			if err = text16.Unmarshal([]byte(c.Expected.Content[0].Text), &expected); err != nil {
				t.Fatal(err)
			}
			removeMCPClocks(actual)
			removeMCPClocks(expected)
			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("complete source report native=%#v source=%#v", actual, expected)
			}
			if actual.(map[string]any)["dispatchRun"].(map[string]any)["mode"] != "dry-run" {
				t.Fatal("MCP arguments enabled a live invocation")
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

func TestDefaultCanonicalClientBindingMatchesOriginalMCPReportBytes(t *testing.T) {
	clock := regexp.MustCompile(`("generatedAt"\s*:\s*)"[^"\\]*"`)
	for _, c := range mcpFixture(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			root := t.TempDir()
			owner := collaboration.NewMCP(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: execution.LaunchContext{CWD: root, Env: []string{"AIOS_NO_WORKSPACE_REGISTRY=1", "AIOS_PROJECT_ROOT=" + root, "AIOS_PROJECT_STATE_DIR=" + filepath.Join(root, ".aios")}}})
			args, err := text16.Marshal(c.Args)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := owner.MCPOrchestrate(context.Background(), args, []byte(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			var actual struct{ Content []struct{ Type, Text string } }
			if json.Unmarshal(raw, &actual) != nil || len(actual.Content) != 1 || len(c.Expected.Content) != 1 {
				t.Fatal(string(raw))
			}
			got := clock.ReplaceAllString(actual.Content[0].Text, `${1}"<generatedAt>"`)
			want := clock.ReplaceAllString(c.Expected.Content[0].Text, `${1}"<generatedAt>"`)
			if got != want {
				t.Fatal("default factory MCP bytes differ from original source", got, want)
			}
		})
	}
}

func TestComposedActualMemoryAndTeamMCPWirePreservesBothServices(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	base, err := memory.NewService(root)
	if err != nil {
		t.Fatal(err)
	}
	owner := collaboration.NewMCP(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: execution.LaunchContext{CWD: root, Env: os.Environ()}})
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
	state := filepath.Join(root, "host-state")
	before := os.Getenv("AIOS_PROJECT_STATE_DIR")
	callerEnv := []string{"AIOS_NO_WORKSPACE_REGISTRY=1", "AIOS_PROJECT_ROOT=" + root}
	owner := collaboration.NewMCP(collaboration.Config{Workspace: filepath.Join(root, "unselected"), Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: execution.LaunchContext{Env: callerEnv}})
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
		code, _ := failure.MCPFailure()
		if code != -32602 {
			t.Fatal("wrong protocol error", code)
		}
	}
}
