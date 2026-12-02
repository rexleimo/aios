package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/gateway"
)

func TestFailoverOn429And502AndConnectionError(t *testing.T) {
	var primaryHits atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := primaryHits.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":{"message":"bad gateway"}}`))
	}))
	defer primary.Close()

	var secondaryHits atomic.Int32
	secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondaryHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chat-secondary", "object": "chat.completion", "model": "backup-up",
			"choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "from-secondary"}, "finish_reason": "stop"}},
		})
	}))
	defer secondary.Close()

	// Dead server to test connection-error failover
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()

	srv, err := gateway.NewServer(gateway.Config{
		Providers: map[string]gateway.ProviderConfig{
			"p-primary":   {BaseURL: primary.URL, Protocols: []string{"openai-chat"}},
			"p-dead":      {BaseURL: deadURL, Protocols: []string{"openai-chat"}},
			"p-secondary": {BaseURL: secondary.URL, Protocols: []string{"openai-chat"}},
		},
		Models: map[string]gateway.ModelConfig{
			"m-primary":   {Provider: "p-primary", Protocols: []string{"openai-chat"}, Fallbacks: []string{"m-secondary"}},
			"m-dead":      {Provider: "p-dead", Protocols: []string{"openai-chat"}, Fallbacks: []string{"m-secondary"}},
			"m-secondary": {Provider: "p-secondary", UpstreamModel: "backup-up", Protocols: []string{"openai-chat"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. 429 on primary -> secondary succeeds
	resp, body := doJSON(t, ts, http.MethodPost, "/v1/chat/completions", map[string]any{
		"model": "m-primary", "messages": []any{map[string]any{"role": "user", "content": "retry 429"}},
	}, nil)
	if resp.StatusCode != http.StatusOK || body["id"] != "chat-secondary" {
		t.Fatalf("expected failover on 429, got status=%d body=%v", resp.StatusCode, body)
	}

	// 2. 502 on primary -> secondary succeeds
	resp, body = doJSON(t, ts, http.MethodPost, "/v1/chat/completions", map[string]any{
		"model": "m-primary", "messages": []any{map[string]any{"role": "user", "content": "retry 502"}},
	}, nil)
	if resp.StatusCode != http.StatusOK || body["id"] != "chat-secondary" {
		t.Fatalf("expected failover on 502, got status=%d body=%v", resp.StatusCode, body)
	}

	// 3. Connection error on dead upstream -> secondary succeeds
	resp, body = doJSON(t, ts, http.MethodPost, "/v1/chat/completions", map[string]any{
		"model": "m-dead", "messages": []any{map[string]any{"role": "user", "content": "retry conn err"}},
	}, nil)
	if resp.StatusCode != http.StatusOK || body["id"] != "chat-secondary" {
		t.Fatalf("expected failover on connection error, got status=%d body=%v", resp.StatusCode, body)
	}

	if secondaryHits.Load() != 3 {
		t.Fatalf("expected 3 secondary hits, got %d", secondaryHits.Load())
	}
	decisions := srv.Decisions()
	if len(decisions) != 3 || decisions[0].FailoverCount != 1 || len(decisions[0].Attempts) != 2 {
		t.Fatalf("unexpected failover decision metadata: %+v", decisions)
	}
}

func TestStreamingPreCommitFailoverOn503(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"message":"overloaded"}}`))
	}))
	defer primary.Close()

	secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"id\":\"s-ok\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"recovered\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	}))
	defer secondary.Close()

	srv, err := gateway.NewServer(gateway.Config{
		Providers: map[string]gateway.ProviderConfig{
			"p1": {BaseURL: primary.URL, Protocols: []string{"openai-chat"}},
			"p2": {BaseURL: secondary.URL, Protocols: []string{"openai-chat"}},
		},
		Models: map[string]gateway.ModelConfig{
			"m1": {Provider: "p1", Protocols: []string{"openai-chat"}},
			"m2": {Provider: "p2", Protocols: []string{"openai-chat"}},
		},
		RoutingGroups: map[string]gateway.GroupConfig{
			"stream-pool": {Members: []string{"m1", "m2"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	reqBody := []byte(`{"model":"aios/group/stream-pool","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	resp, err := http.Post(ts.URL+"/v1/chat/completions", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST stream failover: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"recovered"`) {
		t.Fatalf("expected 200 SSE from secondary after 503, got status=%d body=%s", resp.StatusCode, string(raw))
	}
}

func TestSecretHeaderRedactionAndBodyMasking(t *testing.T) {
	// Direct redaction checks
	h := http.Header{
		"Authorization":   {"Bearer sk-super-secret-value-123456"},
		"X-Api-Key":       {"sk-ant-topsecret-999999999999"},
		"X-Gateway-Token": {"tok-internal-secret"},
		"Content-Type":    {"application/json"},
	}
	redacted := gateway.RedactHeaders(h)
	for _, key := range []string{"Authorization", "X-Api-Key", "X-Gateway-Token"} {
		if redacted[key] != "[REDACTED]" {
			t.Fatalf("header %s was not redacted: %q", key, redacted[key])
		}
	}
	if redacted["Content-Type"] != "application/json" {
		t.Fatalf("non-sensitive Content-Type altered: %q", redacted["Content-Type"])
	}

	// Verify server debug logs NEVER contain secret headers
	var logBuf bytes.Buffer
	var receivedPrompt string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		msgs, _ := payload["messages"].([]any)
		receivedPrompt, _ = msgs[0].(map[string]any)["content"].(string)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chat-mask", "object": "chat.completion", "model": "m1",
			"choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "echo: " + receivedPrompt}, "finish_reason": "stop"}},
		})
	}))
	defer upstream.Close()

	srv, err := gateway.NewServer(gateway.Config{
		Masking: true,
		Logger:  slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Providers: map[string]gateway.ProviderConfig{
			"p1": {BaseURL: upstream.URL, Protocols: []string{"openai-chat"}, APIKey: "sk-provider-secret-9876543210"},
		},
		Models: map[string]gateway.ModelConfig{
			"m1": {Provider: "p1", Protocols: []string{"openai-chat"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, body := doJSON(t, ts, http.MethodPost, "/v1/chat/completions", map[string]any{
		"model":    "m1",
		"messages": []any{map[string]any{"role": "user", "content": "my key is sk-live-secret1234567890"}},
	}, map[string]string{
		"Authorization": "Bearer sk-client-leak-test-000000",
		"X-Api-Key":     "sk-ant-client-leak-111111111",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %v", resp.StatusCode, body)
	}
	// Upstream received masked placeholder, not the raw key!
	if strings.Contains(receivedPrompt, "sk-live-secret1234567890") || !strings.Contains(receivedPrompt, "{{API_KEY_") {
		t.Fatalf("expected masked prompt sent to upstream, got %q", receivedPrompt)
	}
	// Client response restored original value!
	choices := body["choices"].([]any)
	content := choices[0].(map[string]any)["message"].(map[string]any)["content"].(string)
	if !strings.Contains(content, "sk-live-secret1234567890") {
		t.Fatalf("expected unmasked response to client, got %q", content)
	}
	// Logs MUST NOT contain any raw secret!
	logs := logBuf.String()
	for _, secret := range []string{"sk-client-leak-test-000000", "sk-ant-client-leak-111111111", "sk-provider-secret-9876543210"} {
		if strings.Contains(logs, secret) {
			t.Fatalf("secret %q leaked into logs: %s", secret, logs)
		}
	}
}

func TestRunCLIHelpAndGracefulShutdown(t *testing.T) {
	// --help exits 0 without binding
	var out, errBuf bytes.Buffer
	if err := gateway.RunCLI(context.Background(), []string{"--help"}, &out, &errBuf); err != nil {
		t.Fatalf("RunCLI --help returned error: %v", err)
	}
	if !strings.Contains(out.String(), "Usage: aios-native gateway") {
		t.Fatalf("unexpected --help output: %q", out.String())
	}

	out.Reset()
	if err := gateway.RunCLI(context.Background(), []string{"-h"}, &out, &errBuf); err != nil {
		t.Fatalf("RunCLI -h returned error: %v", err)
	}

	// Start server on ephemeral port and verify graceful ctx shutdown
	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- gateway.RunCLI(ctx, []string{"--host", "127.0.0.1", "--port", "0"}, pw, io.Discard)
		_ = pw.Close()
	}()

	var startup struct {
		Event string `json:"event"`
		Addr  string `json:"addr"`
		Port  int    `json:"port"`
	}
	if err := json.NewDecoder(pr).Decode(&startup); err != nil {
		cancel()
		t.Fatalf("decode startup json: %v", err)
	}
	if startup.Event != "gateway-listening" || startup.Port <= 0 {
		cancel()
		t.Fatalf("unexpected startup payload: %+v", startup)
	}

	resp, err := http.Get("http://" + startup.Addr + "/health")
	if err != nil {
		cancel()
		t.Fatalf("GET /health on live CLI server: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("expected 200 /health, got %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected clean shutdown nil error, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RunCLI did not shut down cleanly after ctx cancellation")
	}
}

func TestAIOSRegistryConfigFormatAndStateDirDecisionLog(t *testing.T) {
	var gotPath, gotAuth, gotTenant string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotTenant = r.Header.Get("X-Tenant")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-upstream",
			"content": []any{map[string]any{"type": "text", "text": "hello-aios"}}, "stop_reason": "end_turn",
		})
	}))
	defer upstream.Close()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "model-registry.json")
	stateDir := filepath.Join(dir, "state")
	t.Setenv("AIOS_TEST_UPSTREAM_KEY", "sk-aios-env-ref-secret")
	t.Setenv("AIOS_TEST_TENANT", "tenant-42")
	rawCfg := map[string]any{
		"schemaVersion": 2,
		"activeModel":   "claude-relay",
		"models": map[string]any{
			"claude-relay": map[string]any{"protocols": []string{"claude"}, "upstreamModel": "claude-upstream"},
		},
		"providers": map[string]any{
			"myrelay": map[string]any{
				"baseUrl":       upstream.URL,
				"endpointStyle": "relay",
				"authHeader":    "bearer",
				"apiKeyEnv":     "env:AIOS_TEST_UPSTREAM_KEY",
				"headers":       map[string]string{"X-Tenant": "env:AIOS_TEST_TENANT"},
				"protocols":     []string{"claude"},
				"models":        []string{"claude-relay"},
			},
		},
	}
	b, _ := json.Marshal(rawCfg)
	if err := os.WriteFile(cfgPath, b, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- gateway.RunCLI(ctx, []string{"--host", "127.0.0.1", "--port", "0", "--config", cfgPath, "--state-dir", stateDir}, pw, io.Discard)
		_ = pw.Close()
	}()
	var startup struct {
		Addr string `json:"addr"`
	}
	if err := json.NewDecoder(pr).Decode(&startup); err != nil {
		cancel()
		t.Fatalf("decode startup: %v", err)
	}
	reqBody := bytes.NewBufferString(`{"model":"aios-auto","messages":[{"role":"user","content":"hi"}],"max_tokens":16}`)
	resp, err := http.Post("http://"+startup.Addr+"/v1/messages", "application/json", reqBody)
	if err != nil {
		cancel()
		t.Fatalf("POST /v1/messages: %v", err)
	}
	resp.Body.Close()
	cancel()
	<-done

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if gotPath != "/claude/v1/messages" {
		t.Fatalf("expected relay path /claude/v1/messages, got %q", gotPath)
	}
	if gotAuth != "Bearer sk-aios-env-ref-secret" || gotTenant != "tenant-42" {
		t.Fatalf("unexpected upstream headers auth=%q tenant=%q", gotAuth, gotTenant)
	}
	logBytes, err := os.ReadFile(filepath.Join(stateDir, "decisions.jsonl"))
	if err != nil {
		t.Fatalf("expected decisions.jsonl: %v", err)
	}
	if !strings.Contains(string(logBytes), `"modelId":"claude-relay"`) || strings.Contains(string(logBytes), "sk-aios-env-ref-secret") {
		t.Fatalf("unexpected decisions.jsonl content: %s", string(logBytes))
	}
}
