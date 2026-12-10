package composition_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	httpmcp "github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/mcp"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
)

func previewOwner(t *testing.T) (*httpmcp.Handler, *time.Time, string) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	inv := entry.Invocation{RootDir: root, ProjectRoot: root, HomeDir: home, TempDir: root, Env: map[string]string{"AIOS_HOME": filepath.Join(root, "state")}}
	clock := time.UnixMilli(1000)
	previews := httpmcp.NewPreviews()
	previews.Now = func() time.Time { return clock }
	owner := &httpmcp.Handler{Root: root, Previews: previews, Capability: capability.Port{Identity: "actual-native-configuration"}}
	owner.Capability.Run = func(ctx context.Context, request capability.Request) capability.Result {
		var output bytes.Buffer
		call := inv
		call.Env = map[string]string{"AIOS_HOME": filepath.Join(root, "state")}
		for k, v := range request.Env {
			call.Env[k] = v
		}
		if len(request.Args) == 0 || request.Args[0] != "mcp" {
			return capability.Result{ExitCode: 1, Err: errors.New("unexpected non-MCP request")}
		}
		err := entry.RunMCP(ctx, request.Args[1:], call, &output)
		result := capability.Result{Stdout: output.String()}
		if err != nil {
			result.ExitCode = 1
			result.Stderr = err.Error()
		}
		return result
	}
	return owner, &clock, filepath.Join(home, ".claude.json")
}
func previewRequest(t *testing.T, owner *httpmcp.Handler, method string, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, "http://127.0.0.1/api/mcp", bytes.NewReader(raw))
	response := httptest.NewRecorder()
	owner.ServeHTTP(response, request)
	var result map[string]any
	if err = json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(response.Body.String(), err)
	}
	if strings.Contains(response.Body.String(), "private-fixture") {
		t.Fatal("entry value leaked through preview HTTP", response.Body.String())
	}
	return response.Code, result
}
func previewBody() map[string]any {
	return map[string]any{"action": "add", "client": "claude", "scope": "home", "name": "owned", "entry": map[string]any{"command": "inert", "args": []string{"private-fixture"}}}
}

func TestAntigravityCodeMapPreviewAndInstall(t *testing.T) {
	owner, _, claude := previewOwner(t)
	home := filepath.Dir(claude)
	config := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	legacy := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	const original = `{"mcpServers":{"pencil":{"command":"pencil"}},"other":{"keep":true}}`
	for _, file := range []string{config, legacy} {
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(file string) []byte {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	body := map[string]any{"action": "add", "client": "antigravity", "scope": "home", "name": "code-review-graph", "entry": map[string]any{"command": "uvx", "args": []string{"code-review-graph", "serve"}}}
	status, result := previewRequest(t, owner, "POST", body)
	if status != 409 || result["error"] != "confirmation-required" {
		t.Fatalf("install without approval was not refused: %d %v", status, result)
	}
	body["dryRun"] = true
	status, result = previewRequest(t, owner, "POST", body)
	preview, ok := result["preview"].(map[string]any)
	if status != 200 || result["ok"] != true || !ok || string(read(config)) != original {
		t.Fatalf("expected a read-only preview for Antigravity: %d %v", status, result)
	}
	body["dryRun"], body["confirm"], body["previewId"] = false, true, preview["id"]
	status, result = previewRequest(t, owner, "POST", body)
	if status != 200 || result["ok"] != true || string(read(legacy)) != original {
		t.Fatalf("expected installation only in the desktop config: %d %v", status, result)
	}
	var decoded struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
		Other map[string]bool `json:"other"`
	}
	if err := json.Unmarshal(read(config), &decoded); err != nil {
		t.Fatal(err)
	}
	graph := decoded.MCPServers["code-review-graph"]
	if graph.Command != "uvx" || strings.Join(graph.Args, " ") != "code-review-graph serve" || decoded.MCPServers["pencil"].Command != "pencil" || !decoded.Other["keep"] {
		t.Fatalf("desktop configuration did not preserve and merge entries: %+v", decoded)
	}
}
func issuePreview(t *testing.T, owner *httpmcp.Handler) string {
	t.Helper()
	body := previewBody()
	body["dryRun"] = true
	status, result := previewRequest(t, owner, "POST", body)
	preview, ok := result["preview"].(map[string]any)
	if status != 200 || result["ok"] != true || !ok {
		t.Fatal("actual configuration preview unavailable", status, result)
	}
	if preview["expiresAt"] != float64(301000) {
		t.Fatal("original TTL changed", preview)
	}
	return preview["id"].(string)
}
func TestOriginalPreviewRejectionsUseActualConfiguration(t *testing.T) {
	for _, reason := range []string{"expires-at-exact-now", "already-consumed", "restart", "other-worker", "context-digest-changed", "entry-digest-changed", "bypass-restore"} {
		t.Run("PREVIEW-"+reason, func(t *testing.T) {
			owner, clock, _ := previewOwner(t)
			id := issuePreview(t, owner)
			body := previewBody()
			body["previewId"], body["confirm"] = id, true
			switch reason {
			case "expires-at-exact-now":
				*clock = time.UnixMilli(301000)
			case "already-consumed":
				previewRequest(t, owner, "DELETE", map[string]any{"previewId": id})
			case "restart", "other-worker":
				owner.Previews = httpmcp.NewPreviews()
				owner.Previews.Now = func() time.Time { return *clock }
			case "context-digest-changed":
				owner.Capability.Identity = "different-host-context"
			case "entry-digest-changed":
				body["entry"] = map[string]any{"command": "changed"}
			case "bypass-restore":
				body["restore"] = true
			}
			status, result := previewRequest(t, owner, "POST", body)
			if status != 409 || result["ok"] != false {
				t.Fatal("expired/foreign/unsafe token admitted", status, result)
			}
			body = previewBody()
			body["previewId"], body["confirm"] = id, true
			status, result = previewRequest(t, owner, "POST", body)
			if status != 409 || result["error"] != "preview-required" {
				t.Fatal("token reusable after failed validation", status, result)
			}
			list := decodeObject(t, capability.JSON(context.Background(), owner.Capability, []string{"mcp", "list", "--client", "claude", "--scope", "home", "--json"}))
			data, _ := list["data"].(map[string]any)
			counts, _ := data["counts"].(map[string]any)
			if counts["servers"] != float64(0) {
				t.Fatal("rejection wrote a configuration", list)
			}
		})
	}
}
func TestOriginalPreviewCapacityThroughHTTP(t *testing.T) {
	owner, _, _ := previewOwner(t)
	ids := []string{}
	for i := 0; i < 257; i++ {
		ids = append(ids, issuePreview(t, owner))
	}
	for _, row := range []struct {
		index   int
		message string
	}{{0, "preview-required"}, {1, "unsafe-install-request"}, {256, "unsafe-install-request"}} {
		body := previewBody()
		body["previewId"], body["confirm"], body["restore"] = ids[row.index], true, true
		status, result := previewRequest(t, owner, "POST", body)
		if status != 409 || result["error"] != row.message {
			t.Fatal("original capacity/order changed", row.index, status, result)
		}
	}
}

func TestOriginalPreviewConsumeBeforeAwait(t *testing.T) {
	t.Run("HTTP-MCP-CONSUME-BEFORE-AWAIT", func(t *testing.T) {
		owner, _, _ := previewOwner(t)
		id := issuePreview(t, owner)
		actual := owner.Capability.Run
		entered := make(chan struct{}, 1)
		owner.Capability.Run = func(ctx context.Context, r capability.Request) capability.Result {
			if len(r.Args) > 1 && r.Args[0] == "mcp" && r.Args[1] == "list" {
				entered <- struct{}{}
				<-ctx.Done()
				return capability.Result{ExitCode: 1, Err: ctx.Err()}
			}
			return actual(ctx, r)
		}
		body := previewBody()
		body["previewId"], body["confirm"] = id, true
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		request := httptest.NewRequest("POST", "http://127.0.0.1/api/mcp", bytes.NewReader(raw)).WithContext(ctx)
		first := httptest.NewRecorder()
		done := make(chan struct{})
		go func() { defer close(done); owner.ServeHTTP(first, request) }()
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatal("first operation did not reach actual owner boundary")
		}
		status, result := previewRequest(t, owner, "POST", body)
		if status != 409 || result["error"] != "preview-required" {
			t.Fatal("concurrent request reused pending approval", status, result)
		}
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("cancelled owner did not settle")
		}
		if first.Code != 502 {
			t.Fatal("cancelled inventory became a success", first.Code, first.Body.String())
		}
	})
}
