package gateway_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/gateway"
)

func TestCrossProtocolOpenAIChatToAnthropicNonStreaming(t *testing.T) {
	var upstreamReq map[string]any
	var upstreamPath string
	var upstreamVersion string

	anthropicMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamPath = r.URL.Path
		upstreamVersion = r.Header.Get("anthropic-version")
		_ = json.NewDecoder(r.Body).Decode(&upstreamReq)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":          "msg_ant_42",
			"type":        "message",
			"role":        "assistant",
			"model":       "claude-sonnet-4-6",
			"stop_reason": "tool_use",
			"content": []any{
				map[string]any{"type": "text", "text": "Checking weather..."},
				map[string]any{"type": "tool_use", "id": "toolu_1", "name": "get_weather", "input": map[string]any{"city": "Tokyo"}},
			},
			"usage": map[string]any{"input_tokens": 18, "output_tokens": 27},
		})
	}))
	defer anthropicMock.Close()

	srv, err := gateway.NewServer(gateway.Config{
		Providers: map[string]gateway.ProviderConfig{
			"ant": {BaseURL: anthropicMock.URL, Protocols: []string{"claude"}, APIKey: "sk-ant-key1234567890"},
		},
		Models: map[string]gateway.ModelConfig{
			"claude-sonnet": {Provider: "ant", UpstreamModel: "claude-sonnet-4-6", Protocols: []string{"claude"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, body := doJSON(t, ts, http.MethodPost, "/v1/chat/completions", map[string]any{
		"model":      "claude-sonnet",
		"max_tokens": 256,
		"messages": []any{
			map[string]any{"role": "system", "content": "Be concise."},
			map[string]any{"role": "user", "content": "Weather in Tokyo?"},
		},
		"tools": []any{
			map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        "get_weather",
					"description": "Lookup weather",
					"parameters":  map[string]any{"type": "object", "properties": map[string]any{"city": map[string]any{"type": "string"}}},
				},
			},
		},
	}, nil)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %v", resp.StatusCode, body)
	}
	if upstreamPath != "/v1/messages" || upstreamVersion != "2023-06-01" {
		t.Fatalf("expected Anthropic /v1/messages with version header, got path=%q version=%q", upstreamPath, upstreamVersion)
	}
	if upstreamReq["system"] != "Be concise." || upstreamReq["model"] != "claude-sonnet-4-6" {
		t.Fatalf("unexpected translated Anthropic request: %v", upstreamReq)
	}

	// Verify translated OpenAI Chat response
	if body["object"] != "chat.completion" || body["model"] != "claude-sonnet" {
		t.Fatalf("unexpected OpenAI response envelope: %v", body)
	}
	choices, _ := body["choices"].([]any)
	choice0, _ := choices[0].(map[string]any)
	if choice0["finish_reason"] != "tool_calls" {
		t.Fatalf("expected finish_reason=tool_calls, got %v", choice0["finish_reason"])
	}
	msg, _ := choice0["message"].(map[string]any)
	if msg["content"] != "Checking weather..." {
		t.Fatalf("expected content text, got %v", msg["content"])
	}
	calls, _ := msg["tool_calls"].([]any)
	if len(calls) != 1 {
		t.Fatalf("expected 1 tool_call, got %v", calls)
	}
	usage, _ := body["usage"].(map[string]any)
	if usage["prompt_tokens"] != float64(18) || usage["completion_tokens"] != float64(27) {
		t.Fatalf("unexpected translated usage: %v", usage)
	}
}

func TestCrossProtocolAnthropicToOpenAIChatNonStreaming(t *testing.T) {
	var upstreamReq map[string]any
	var upstreamPath string

	openaiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&upstreamReq)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":     "chatcmpl_99",
			"object": "chat.completion",
			"model":  "gpt-5-upstream",
			"choices": []any{map[string]any{
				"index":         0,
				"finish_reason": "tool_calls",
				"message": map[string]any{
					"role":    "assistant",
					"content": "Running lookup.",
					"tool_calls": []any{map[string]any{
						"id": "call_abc", "type": "function",
						"function": map[string]any{"name": "search", "arguments": `{"q":"aios"}`},
					}},
				},
			}},
			"usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 22},
		})
	}))
	defer openaiMock.Close()

	srv, err := gateway.NewServer(gateway.Config{
		Providers: map[string]gateway.ProviderConfig{
			"oai": {BaseURL: openaiMock.URL, Protocols: []string{"openai-chat"}, APIKey: "sk-oai-key1234567890"},
		},
		Models: map[string]gateway.ModelConfig{
			"gpt-5": {Provider: "oai", UpstreamModel: "gpt-5-upstream", Protocols: []string{"openai-chat"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, body := doJSON(t, ts, http.MethodPost, "/v1/messages", map[string]any{
		"model":      "gpt-5",
		"max_tokens": 512,
		"system":     "System rule",
		"messages": []any{
			map[string]any{"role": "user", "content": "Find aios docs"},
		},
		"tools": []any{
			map[string]any{
				"name":         "search",
				"description":  "Search docs",
				"input_schema": map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}},
			},
		},
	}, nil)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %v", resp.StatusCode, body)
	}
	if upstreamPath != "/v1/chat/completions" {
		t.Fatalf("expected OpenAI /v1/chat/completions, got %q", upstreamPath)
	}
	upMsgs, _ := upstreamReq["messages"].([]any)
	if len(upMsgs) != 2 || upMsgs[0].(map[string]any)["role"] != "system" {
		t.Fatalf("expected hoisted system message in OpenAI request: %v", upMsgs)
	}

	// Verify translated Anthropic response
	if body["type"] != "message" || body["stop_reason"] != "tool_use" || body["model"] != "gpt-5" {
		t.Fatalf("unexpected Anthropic response envelope: %v", body)
	}
	content, _ := body["content"].([]any)
	if len(content) != 2 {
		t.Fatalf("expected 2 Anthropic content blocks (text + tool_use), got %v", content)
	}
	toolBlock, _ := content[1].(map[string]any)
	if toolBlock["type"] != "tool_use" || toolBlock["id"] != "call_abc" || toolBlock["name"] != "search" {
		t.Fatalf("unexpected tool_use block: %v", toolBlock)
	}
	usage, _ := body["usage"].(map[string]any)
	if usage["input_tokens"] != float64(11) || usage["output_tokens"] != float64(22) {
		t.Fatalf("unexpected Anthropic usage: %v", usage)
	}
}

func TestCrossProtocolResponsesToAnthropicAndUpstreamError(t *testing.T) {
	anthropicMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req["system"] == "trigger-error" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": map[string]any{"message": "bad upstream input"}})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_r1", "type": "message", "role": "assistant", "model": "claude-up",
			"content": []any{map[string]any{"type": "text", "text": "hello from claude"}}, "stop_reason": "end_turn",
			"usage": map[string]any{"input_tokens": 5, "output_tokens": 7},
		})
	}))
	defer anthropicMock.Close()

	srv, err := gateway.NewServer(gateway.Config{
		Providers: map[string]gateway.ProviderConfig{
			"ant": {BaseURL: anthropicMock.URL, Protocols: []string{"claude"}},
		},
		Models: map[string]gateway.ModelConfig{
			"claude-r": {Provider: "ant", UpstreamModel: "claude-up", Protocols: []string{"claude"}},
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, body := doJSON(t, ts, http.MethodPost, "/v1/responses", map[string]any{
		"model": "claude-r", "instructions": "Be helpful", "input": "Hi",
	}, nil)
	if resp.StatusCode != http.StatusOK || body["object"] != "response" || body["status"] != "completed" {
		t.Fatalf("unexpected /v1/responses translation: status=%d body=%v", resp.StatusCode, body)
	}
	output, _ := body["output"].([]any)
	if len(output) != 1 {
		t.Fatalf("expected 1 output item, got %v", output)
	}

	// Upstream error should be returned in OpenAI error shape, never converted into a completion.
	resp, body = doJSON(t, ts, http.MethodPost, "/v1/responses", map[string]any{
		"model": "claude-r", "instructions": "trigger-error", "input": "Hi",
	}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 propagated, got %d", resp.StatusCode)
	}
	errObj, _ := body["error"].(map[string]any)
	if errObj["message"] != "bad upstream input" {
		t.Fatalf("expected translated error message, got %v", body)
	}
}
