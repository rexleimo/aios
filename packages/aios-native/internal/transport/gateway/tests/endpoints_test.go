package gateway_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/gateway"
)

func doJSON(t *testing.T, ts *httptest.Server, method, path string, body any, headers map[string]string) (*http.Response, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	rawResp, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	var parsed map[string]any
	_ = json.Unmarshal(rawResp, &parsed)
	return resp, parsed
}

func TestHealthAndModelsEndpoints(t *testing.T) {
	// Empty config -> ready=false, code=NO_ROUTE_CONFIGURED
	emptySrv, err := gateway.NewServer(gateway.Config{})
	if err != nil {
		t.Fatalf("NewServer empty: %v", err)
	}
	emptyTS := httptest.NewServer(emptySrv.Handler())
	defer emptyTS.Close()

	resp, body := doJSON(t, emptyTS, http.MethodGet, "/health", nil, nil)
	if resp.StatusCode != http.StatusOK || body["ok"] != true || body["ready"] != false || body["code"] != "NO_ROUTE_CONFIGURED" {
		t.Fatalf("unexpected empty health: status=%d body=%v", resp.StatusCode, body)
	}

	// Configured server with models + routing group
	srv, err := gateway.NewServer(gateway.Config{
		ActiveModel: "gpt-test",
		Providers: map[string]gateway.ProviderConfig{
			"openai":    {BaseURL: "http://127.0.0.1:9999", Protocols: []string{"openai-chat", "openai-response"}, APIKey: "sk-test-1234567890abcdef"},
			"anthropic": {BaseURL: "http://127.0.0.1:9998", Protocols: []string{"claude"}, APIKey: "sk-ant-1234567890abcdef"},
		},
		Models: map[string]gateway.ModelConfig{
			"gpt-test":    {Provider: "openai", Protocols: []string{"openai-chat", "openai-response"}, Label: "GPT Test"},
			"claude-test": {Provider: "anthropic", Protocols: []string{"claude"}, Label: "Claude Test"},
		},
		RoutingGroups: map[string]gateway.GroupConfig{
			"primary": {Name: "Primary Pool", Members: []string{"claude-test", "gpt-test"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer configured: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, body = doJSON(t, ts, http.MethodGet, "/health", nil, nil)
	if resp.StatusCode != http.StatusOK || body["ready"] != true || body["readyModels"] != float64(2) {
		t.Fatalf("unexpected ready health: status=%d body=%v", resp.StatusCode, body)
	}

	// OpenAI /v1/models list format
	resp, body = doJSON(t, ts, http.MethodGet, "/v1/models", nil, nil)
	if resp.StatusCode != http.StatusOK || body["object"] != "list" {
		t.Fatalf("unexpected /v1/models: status=%d body=%v", resp.StatusCode, body)
	}
	data, _ := body["data"].([]any)
	if len(data) != 4 { // aios-auto + 2 models + 1 group
		t.Fatalf("expected 4 models in catalog, got %d: %v", len(data), data)
	}

	// Anthropic /v1/models list format when Anthropic-Version is sent
	resp, body = doJSON(t, ts, http.MethodGet, "/v1/models", nil, map[string]string{"Anthropic-Version": "2023-06-01"})
	if resp.StatusCode != http.StatusOK || body["has_more"] != false || body["first_id"] != "aios-auto" {
		t.Fatalf("unexpected claude /v1/models: status=%d body=%v", resp.StatusCode, body)
	}

	// Single model lookup + 404
	resp, body = doJSON(t, ts, http.MethodGet, "/v1/models/gpt-test", nil, nil)
	if resp.StatusCode != http.StatusOK || body["id"] != "gpt-test" {
		t.Fatalf("unexpected /v1/models/gpt-test: status=%d body=%v", resp.StatusCode, body)
	}
	resp, _ = doJSON(t, ts, http.MethodGet, "/v1/models/missing", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown model, got %d", resp.StatusCode)
	}
}

func TestNativePassthroughAllThreeEndpoints(t *testing.T) {
	var seenPaths []string
	var seenAuths []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.URL.Path)
		seenAuths = append(seenAuths, r.Header.Get("Authorization")+r.Header.Get("x-api-key"))
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/chat/completions":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "chatcmpl-1", "object": "chat.completion", "model": "gpt-upstream",
				"choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "chat-ok"}, "finish_reason": "stop"}},
			})
		case "/v1/responses":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "resp-1", "object": "response", "status": "completed", "model": "gpt-upstream",
				"output": []any{map[string]any{"id": "msg_0", "type": "message", "status": "completed", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "resp-ok"}}}},
			})
		case "/v1/messages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "msg-1", "type": "message", "role": "assistant", "model": "claude-upstream",
				"content": []any{map[string]any{"type": "text", "text": "claude-ok"}}, "stop_reason": "end_turn",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	srv, err := gateway.NewServer(gateway.Config{
		Providers: map[string]gateway.ProviderConfig{
			"openai":    {BaseURL: upstream.URL, Protocols: []string{"openai-chat", "openai-response"}, APIKey: "sk-openai-secretkey1234"},
			"anthropic": {BaseURL: upstream.URL, Protocols: []string{"claude"}, APIKey: "sk-ant-secretkey123456"},
		},
		Models: map[string]gateway.ModelConfig{
			"gpt-5":    {Provider: "openai", UpstreamModel: "gpt-upstream", Protocols: []string{"openai-chat", "openai-response"}},
			"claude-5": {Provider: "anthropic", UpstreamModel: "claude-upstream", Protocols: []string{"claude"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. /v1/chat/completions
	resp, body := doJSON(t, ts, http.MethodPost, "/v1/chat/completions", map[string]any{
		"model": "gpt-5", "messages": []any{map[string]any{"role": "user", "content": "hi"}},
	}, nil)
	if resp.StatusCode != http.StatusOK || body["id"] != "chatcmpl-1" {
		t.Fatalf("chat completions failed: status=%d body=%v", resp.StatusCode, body)
	}

	// 2. /v1/responses
	resp, body = doJSON(t, ts, http.MethodPost, "/v1/responses", map[string]any{
		"model": "gpt-5", "input": "hello responses",
	}, nil)
	if resp.StatusCode != http.StatusOK || body["id"] != "resp-1" {
		t.Fatalf("responses failed: status=%d body=%v", resp.StatusCode, body)
	}

	// 3. /v1/messages
	resp, body = doJSON(t, ts, http.MethodPost, "/v1/messages", map[string]any{
		"model": "claude-5", "max_tokens": 128, "messages": []any{map[string]any{"role": "user", "content": "hi claude"}},
	}, nil)
	if resp.StatusCode != http.StatusOK || body["id"] != "msg-1" {
		t.Fatalf("messages failed: status=%d body=%v", resp.StatusCode, body)
	}

	if len(seenPaths) != 3 || seenPaths[0] != "/v1/chat/completions" || seenPaths[1] != "/v1/responses" || seenPaths[2] != "/v1/messages" {
		t.Fatalf("unexpected upstream paths: %v", seenPaths)
	}
	if !strings.HasPrefix(seenAuths[0], "Bearer sk-openai-") || !strings.HasPrefix(seenAuths[2], "sk-ant-") {
		t.Fatalf("unexpected upstream auth headers: %v", seenAuths)
	}
}

func TestTrustBoundaryAndRoleSelectionRouting(t *testing.T) {
	var routedModel string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		routedModel, _ = payload["model"].(string)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chat-role", "object": "chat.completion", "model": routedModel,
			"choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "routed"}, "finish_reason": "stop"}},
		})
	}))
	defer upstream.Close()

	srv, err := gateway.NewServer(gateway.Config{
		IntakeToken: "gw-secret-token",
		ActiveModel: "default-model",
		Providers: map[string]gateway.ProviderConfig{
			"p1": {BaseURL: upstream.URL, Protocols: []string{"openai-chat"}},
		},
		Models: map[string]gateway.ModelConfig{
			"default-model":  {Provider: "p1", UpstreamModel: "default-up", Protocols: []string{"openai-chat"}},
			"reviewer-model": {Provider: "p1", UpstreamModel: "reviewer-up", Protocols: []string{"openai-chat"}},
		},
		RoleDefaults: map[string]gateway.RoleDefault{
			"reviewer": {TaskType: "code-review", PreferredModel: "reviewer-model"},
		},
		RoutingRules: []gateway.RoutingRule{
			{TaskType: "code-review", Primary: "reviewer-model", Fallback: []string{"default-model"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Cross-origin rejected
	resp, body := doJSON(t, ts, http.MethodPost, "/v1/chat/completions", map[string]any{
		"messages": []any{map[string]any{"role": "user", "content": "hi"}},
	}, map[string]string{"Origin": "https://evil.example", "X-Gateway-Token": "gw-secret-token"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Origin header, got %d (%v)", resp.StatusCode, body)
	}

	// Missing intake token rejected
	resp, _ = doJSON(t, ts, http.MethodPost, "/v1/chat/completions", map[string]any{
		"messages": []any{map[string]any{"role": "user", "content": "hi"}},
	}, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without intake token, got %d", resp.StatusCode)
	}

	// Route by X-Gateway-Role header via modelrouter/selection
	resp, _ = doJSON(t, ts, http.MethodPost, "/clients/codex/v1/chat/completions", map[string]any{
		"model": "aios-auto", "messages": []any{map[string]any{"role": "user", "content": "review this"}},
	}, map[string]string{"X-Gateway-Token": "gw-secret-token", "X-Gateway-Role": "reviewer"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for role-routed request, got %d", resp.StatusCode)
	}
	if routedModel != "reviewer-up" {
		t.Fatalf("expected reviewer-up via selection.ResolveRole, got %q", routedModel)
	}
}
