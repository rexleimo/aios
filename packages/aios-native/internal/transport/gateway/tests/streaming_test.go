package gateway_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/gateway"
)

func TestCrossProtocolSSEOpenAIToAnthropicAndReverse(t *testing.T) {
	openaiSSE := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`data: {"id":"chat_s1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello "},"finish_reason":null}]}` + "\n\n",
			`data: {"id":"chat_s1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"world!"},"finish_reason":null}]}` + "\n\n",
			`data: {"id":"chat_s1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"ping","arguments":"{\"a\":"}}]},"finish_reason":null}]}` + "\n\n",
			`data: {"id":"chat_s1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]},"finish_reason":null}]}` + "\n\n",
			`data: {"id":"chat_s1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n",
			"data: [DONE]\n\n",
		}
		for _, c := range chunks {
			_, _ = io.WriteString(w, c)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer openaiSSE.Close()

	anthropicSSE := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		events := []string{
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_s2\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"claude-up\",\"content\":[],\"usage\":{\"input_tokens\":10,\"output_tokens\":0}}}\n\n",
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi \"}}\n\n",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"there\"}}\n\n",
			"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n",
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":4}}\n\n",
			"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
		}
		for _, ev := range events {
			_, _ = io.WriteString(w, ev)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer anthropicSSE.Close()

	srv, err := gateway.NewServer(gateway.Config{
		Providers: map[string]gateway.ProviderConfig{
			"oai": {BaseURL: openaiSSE.URL, Protocols: []string{"openai-chat"}},
			"ant": {BaseURL: anthropicSSE.URL, Protocols: []string{"claude"}},
		},
		Models: map[string]gateway.ModelConfig{
			"gpt-stream":    {Provider: "oai", Protocols: []string{"openai-chat"}},
			"claude-stream": {Provider: "ant", Protocols: []string{"claude"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Anthropic client -> OpenAI SSE upstream
	reqBody, _ := json.Marshal(map[string]any{
		"model": "gpt-stream", "stream": true, "max_tokens": 128,
		"messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	resp, err := http.Post(ts.URL+"/v1/messages", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST /v1/messages stream: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	text := string(raw)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("expected 200 text/event-stream, got %d ct=%q body=%s", resp.StatusCode, resp.Header.Get("Content-Type"), text)
	}
	for _, want := range []string{"event: message_start", "event: content_block_start", `"text_delta"`, `"Hello "`, `"world!"`, `"tool_use"`, `"input_json_delta"`, `"stop_reason":"tool_use"`, "event: message_stop"} {
		if !strings.Contains(text, want) {
			t.Fatalf("Anthropic SSE missing %q in:\n%s", want, text)
		}
	}

	// 2. OpenAI Chat client -> Anthropic SSE upstream
	reqBody, _ = json.Marshal(map[string]any{
		"model": "claude-stream", "stream": true,
		"messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	resp, err = http.Post(ts.URL+"/v1/chat/completions", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST /v1/chat/completions stream: %v", err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	text = string(raw)
	for _, want := range []string{`"chat.completion.chunk"`, `"Hi "`, `"there"`, `"finish_reason":"stop"`, "data: [DONE]"} {
		if !strings.Contains(text, want) {
			t.Fatalf("OpenAI Chat SSE missing %q in:\n%s", want, text)
		}
	}

	// 3. OpenAI Responses client -> Anthropic SSE upstream
	reqBody, _ = json.Marshal(map[string]any{
		"model": "claude-stream", "stream": true, "input": "hi",
	})
	resp, err = http.Post(ts.URL+"/v1/responses", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST /v1/responses stream: %v", err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	text = string(raw)
	for _, want := range []string{"event: response.created", "event: response.output_text.delta", `"Hi "`, `"there"`, "event: response.completed"} {
		if !strings.Contains(text, want) {
			t.Fatalf("OpenAI Responses SSE missing %q in:\n%s", want, text)
		}
	}
}

func TestMidStreamClientDisconnectCancelsUpstream(t *testing.T) {
	upstreamCancelled := make(chan struct{}, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "data: {\"id\":\"s1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"chunk-1\"},\"finish_reason\":null}]}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		// Hold the stream open until the client/gateway cancels it.
		select {
		case <-r.Context().Done():
			select {
			case upstreamCancelled <- struct{}{}:
			default:
			}
		case <-time.After(5 * time.Second):
		}
	}))
	defer upstream.Close()

	srv, err := gateway.NewServer(gateway.Config{
		Providers: map[string]gateway.ProviderConfig{
			"oai": {BaseURL: upstream.URL, Protocols: []string{"openai-chat"}},
		},
		Models: map[string]gateway.ModelConfig{
			"slow-stream": {Provider: "oai", Protocols: []string{"openai-chat"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithCancel(context.Background())
	reqBody := []byte(`{"model":"slow-stream","stream":true,"messages":[{"role":"user","content":"stream forever"}]}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/v1/chat/completions", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do stream request: %v", err)
	}

	// Read first SSE chunk, then disconnect immediately.
	reader := bufio.NewReader(resp.Body)
	firstLine, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(firstLine, "chunk-1") {
		t.Fatalf("expected first chunk, got line=%q err=%v", firstLine, err)
	}
	cancel()
	_ = resp.Body.Close()

	select {
	case <-upstreamCancelled:
		// Upstream request was promptly aborted!
	case <-time.After(2 * time.Second):
		t.Fatal("upstream request was NOT cancelled after mid-stream client disconnect")
	}
}
