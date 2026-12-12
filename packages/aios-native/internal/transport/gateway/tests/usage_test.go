package gateway_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/gateway"
)

type usageTransport struct{ kind, data string }

func TestConsoleGroupRouting(t *testing.T) {
	for _, mode := range []string{"ordered", "smart", "rotate", "usage"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "registry.json")
			data := fmt.Sprintf(`{"activeModel":"group:pool","providers":{"p":{"baseUrl":"http://localhost:1/v1","authMode":"none","models":["off","a","b"]}},
				"models":{"off":{"enabled":false},"a":{},"b":{}},
				"routingGroups":{"pool":{"routing":%q,"models":["off","a","b"]},"paused":{"enabled":false,"models":["a"]}}}`, mode)
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := gateway.LoadConfigFile(path)
			if err != nil {
				t.Fatal(err)
			}
			r, err := gateway.NewRouter(cfg)
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"OFF", "group:paused"} {
				if _, err := r.Resolve(context.Background(), gateway.RouteRequest{RequestedModel: target}); err == nil {
					t.Errorf("disabled target %s accepted", target)
				}
			}
			for i, target := range []string{"aios-auto", "group:pool", "pool", "aios-auto"} {
				if h := r.Health(); !h.DefaultRouteReady || h.ReadyModels != 2 || len(r.ListModels()) != 4 {
					t.Fatalf("catalog disagrees with saved group: %+v", h)
				}
				got, err := r.Resolve(context.Background(), gateway.RouteRequest{RequestedModel: target})
				want := "a"
				if (mode == "rotate" || mode == "usage") && i%2 == 1 {
					want = "b"
				}
				if err != nil || len(got) != 2 || got[0].ModelID != want || got[1].ModelID == want {
					t.Fatalf("request %d: want %s first with one fallback, got %d candidates, err=%v", i, want, len(got), err)
				}
			}
		})
	}
}

func TestGatewayConfigurationHealth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	for _, active := range []string{"", "a"} {
		data := []byte(fmt.Sprintf(`{"activeModel":%q,"providers":{"p":{"baseUrl":"http://127.0.0.1:3425/v1","authMode":"none","models":["a","b"],"protocols":["openai-chat"]}},"models":{"a":{"protocols":["openai-chat"]},"b":{"protocols":["openai-chat"]}}}`, active))
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := gateway.LoadConfigFile(path)
		if err != nil {
			t.Fatal(err)
		}
		srv, err := gateway.NewServer(cfg)
		if err != nil {
			t.Fatal(err)
		}
		out := httptest.NewRecorder()
		srv.Handler().ServeHTTP(out, httptest.NewRequest("GET", "/health", nil))
		var health gateway.M
		if json.Unmarshal(out.Body.Bytes(), &health) != nil || health["ready"] != true ||
			health["defaultRouteReady"] != (active != "") || health["loadedRevision"] != fmt.Sprintf("%x", sha256.Sum256(data)) {
			t.Fatalf("unexpected configuration status %s", out.Body.String())
		}
	}
}

func (u usageTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Body.Close()
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {u.kind}}, Body: io.NopCloser(strings.NewReader(u.data))}, nil
}

func usageGateway(t testing.TB, protocol, kind, data string) *gateway.Server {
	t.Helper()
	srv, err := gateway.NewServer(gateway.Config{
		HTTPClient: &http.Client{Transport: usageTransport{kind, data}},
		Providers:  map[string]gateway.ProviderConfig{"source": {BaseURL: "https://example.invalid", Protocols: []string{protocol}}},
		Models:     map[string]gateway.ModelConfig{"sample": {Provider: "source", Protocols: []string{protocol}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

const chatDelta = "data: {\"choices\":[{\"delta\":{\"content\":\"sample-private\"}}]}\n\n"
const chatTotals = `{"usage":{"prompt_tokens":100,"completion_tokens":9,"prompt_tokens_details":{"cached_tokens":80}}}`

func TestGatewayUsage(t *testing.T) {
	const claudeStream = "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":17,\"cache_creation_input_tokens\":3,\"cache_read_input_tokens\":80,\"output_tokens\":1}}}\n\n" +
		"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"x\"}}\n\n" +
		"data: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":9}}\n\n"
	const responses = `{"usage":{"input_tokens":100,"output_tokens":9,"input_tokens_details":{"cached_tokens":80}}}`
	for _, tc := range []struct {
		name, protocol, path, data string
		stream, translated         bool
	}{
		{"chat", "openai-chat", "/v1/chat/completions", chatTotals, false, false},
		{"chat-stream", "openai-chat", "/v1/chat/completions", chatDelta + "data: " + chatTotals + "\n\ndata: [DONE]\n\n", true, false},
		{"claude", "claude", "/v1/messages", `{"usage":{"input_tokens":17,"cache_read_input_tokens":80,"cache_creation_input_tokens":3,"output_tokens":9}}`, false, false},
		{"claude-stream", "claude", "/v1/messages", claudeStream, true, false},
		{"translated", "claude", "/v1/chat/completions", claudeStream, true, true},
		{"responses", "openai-response", "/v1/responses", responses, false, false},
		{"responses-stream", "openai-response", "/v1/responses", "data: {\"type\":\"response.output_text.delta\",\"delta\":\"x\"}\r\n\r\ndata: {\"type\":\"response.completed\",\"response\":" + responses + "}\r\n\r\n", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kind := "application/json"
			if tc.stream {
				kind = "text/event-stream"
			}
			srv := usageGateway(t, tc.protocol, kind, tc.data)
			body := fmt.Sprintf(`{"model":"sample","stream":%t,"input":"hi","messages":[{"role":"user","content":"sample-private"}],"max_tokens":100}`, tc.stream)
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, httptest.NewRequest("POST", tc.path, strings.NewReader(body)))
			if w.Code != 200 || (!tc.translated && w.Body.String() != tc.data) {
				t.Fatalf("response %d %q", w.Code, w.Body.String())
			}
			raw, _ := json.Marshal(srv.Decisions()[0])
			var d struct {
				Usage        map[string]int
				FirstTokenMs *int64
			}
			if err := json.Unmarshal(raw, &d); err != nil {
				t.Fatal(err)
			}
			if d.Usage["prompt_tokens"] != 100 || d.Usage["cached_tokens"] != 80 || d.Usage["output_tokens"] != 9 || (d.FirstTokenMs != nil) != tc.stream || strings.Contains(string(raw), "sample-private") {
				t.Errorf("incorrect decision %s", raw)
			}
		})
	}
}

func TestStreamWithoutMeasurements(t *testing.T) {
	const frames = ": heartbeat\r\n\r\ndata: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"content\":\"\"}}]}\n\n" +
		"data: {\"usage\":{\"prompt_tokens\":-1}}\n\ndata: [DONE]\n\n"
	srv := usageGateway(t, "openai-chat", "text/event-stream", frames)
	w := httptest.NewRecorder()
	body := `{"model":"sample","stream":true,"messages":[{"role":"user","content":"hi"}]}`
	srv.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body)))
	raw, err := json.Marshal(srv.Decisions()[0])
	if err != nil || w.Body.String() != frames || strings.Contains(string(raw), "firstTokenMs") || strings.Contains(string(raw), "usage") {
		t.Fatalf("metadata-only stream must pass through without fabricated measurements: %s (%v)", raw, err)
	}
}

func TestLongMaskedStreamPreservesFraming(t *testing.T) {
	store := gateway.NewMaskStore()
	const value = "sample@example.invalid"
	placeholder := gateway.MaskText(value, store)
	prefix := "data: " + strings.Repeat("x", 4084)
	const tail = "\r\n\r\ndata: [DONE]\n\n"
	upstream := io.NopCloser(strings.NewReader(prefix + placeholder + tail))
	w := httptest.NewRecorder()
	err := gateway.StreamResponse(context.Background(), w, upstream, registry.Chat, registry.Chat, "sample", store)
	if err != nil || placeholder == value || w.Body.String() != prefix+value+tail || !w.Flushed {
		t.Fatalf("placeholder split across read buffer was not restored: %v", err)
	}
}

func BenchmarkGatewayStream(b *testing.B) {
	data := strings.Repeat(chatDelta, 1000) + "data: " + chatTotals + "\n\ndata: [DONE]\n\n"
	srv := usageGateway(b, "openai-chat", "text/event-stream", data)
	body := `{"model":"sample","stream":true,"messages":[{"role":"user","content":"` + strings.Repeat("a", 128<<10) + `"}]}`
	b.ReportAllocs()
	for b.Loop() {
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body)))
		if w.Code != 200 || w.Body.Len() != len(data) {
			b.Fatal("incomplete stream")
		}
	}
}
