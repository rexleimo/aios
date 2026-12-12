package gateway_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/gateway"
)

func TestAutomaticIntentRoutesToolContinuations(t *testing.T) {
	observed := make(chan string, 16)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body gateway.M
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid fixture request", http.StatusBadRequest)
			return
		}
		model, _ := body["model"].(string)
		observed <- model
		w.Header().Set("Content-Type", "application/json")
		if model == "classifier" {
			if r.Header.Get("Authorization") != "Bearer fixture-key" {
				t.Error("classifier received incorrect provider credentials")
			}
			var prompt strings.Builder
			_ = json.NewEncoder(&prompt).Encode(body["messages"])
			if strings.Contains(prompt.String(), "probe@example.com") || !strings.Contains(prompt.String(), "EMAIL_") {
				t.Error("classifier did not receive masked user input")
			}
			if strings.Contains(prompt.String(), "redirect") {
				w.Header().Set("Location", "/unexpected-redirect")
				w.WriteHeader(http.StatusTemporaryRedirect)
				return
			}
			confidence := `0.9`
			if strings.Contains(prompt.String(), "uncertain") {
				confidence = `0.2`
			}
			content := `{"intent":"tests","confidence":` + confidence + `}`
			_ = json.NewEncoder(w).Encode(gateway.M{"choices": gateway.A{gateway.M{"message": gateway.M{"content": content}}},
				"usage": gateway.M{"prompt_tokens": 10, "completion_tokens": 2}})
			return
		}
		var response gateway.M
		switch r.URL.Path {
		case "/v1/chat/completions":
			response = gateway.M{"id": "chatcmpl_fixture", "object": "chat.completion", "model": model, "choices": gateway.A{gateway.M{"message": gateway.M{"role": "assistant", "content": "fixture response"}}}}
		case "/v1/responses":
			response = gateway.M{"id": "resp_fixture", "object": "response", "model": model, "status": "completed", "output": gateway.A{}}
		default:
			response = gateway.M{"type": "message", "role": "assistant", "model": model, "content": gateway.A{gateway.M{"type": "text", "text": "fixture response"}}}
		}
		response["usage"] = gateway.M{"input_tokens": 20, "cache_read_input_tokens": 80, "output_tokens": 9}
		_ = json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(upstream.Close)
	path := filepath.Join(t.TempDir(), "model-registry.json")
	protocols := []string{"claude", "openai-chat", "openai-response"}
	config := gateway.M{
		"schemaVersion": 2, "activeModel": "default", "masking": true,
		"models": gateway.M{
			"default":    gateway.M{"protocols": protocols, "pricingUsdPerMillion": gateway.M{"input": 4, "cached": 2, "output": 20}},
			"target":     gateway.M{"protocols": protocols, "pricingUsdPerMillion": gateway.M{"input": 2, "cached": 1, "output": 10}},
			"classifier": gateway.M{"protocols": []string{"openai-chat"}, "pricingUsdPerMillion": gateway.M{"input": 1, "output": 5}},
		},
		"providers": gateway.M{"local": gateway.M{
			"baseUrl": upstream.URL, "apiKey": "fixture-key", "endpointStyle": "relay",
			"protocols": protocols, "models": []string{"default", "target", "classifier"},
		}},
		"intentRouting": gateway.M{
			"enabled": true, "classifierModel": "classifier", "confidenceThreshold": 0.6,
			"intents": []gateway.M{{"id": "tests", "description": "write tests", "modelId": "model:target"}},
		},
	}
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := gateway.LoadConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	server, err := gateway.NewServer(loaded)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := httptest.NewServer(server.Handler())
	t.Cleanup(endpoint.Close)
	user := gateway.M{"role": "user", "content": "write a test for probe@example.com"}
	continuation := gateway.A{user, gateway.M{"role": "assistant", "content": gateway.A{gateway.M{"type": "tool_use", "id": "task-1", "name": "fixture", "input": gateway.M{}}}}, gateway.M{"role": "user", "content": gateway.A{gateway.M{"type": "tool_result", "tool_use_id": "task-1", "content": "complete"}}}}
	request := func(t *testing.T, path string, payload gateway.M, headers map[string]string, wantModel string, wantCalls ...string) {
		t.Helper()
		response, body := doJSON(t, endpoint, "POST", path, payload, headers)
		var calls []string
		for len(observed) > 0 {
			calls = append(calls, <-observed)
		}
		if response.StatusCode != http.StatusOK || !reflect.DeepEqual(calls, wantCalls) {
			t.Fatalf("expected route %q with calls %v, got HTTP %d and calls %v (%v)", wantModel, wantCalls, response.StatusCode, calls, body)
		}
		decisions := server.Decisions()
		if got := decisions[len(decisions)-1].ModelID; got != wantModel {
			t.Fatalf("recorded model = %q, want %q", got, wantModel)
		}
	}
	post := func(t *testing.T, model string, messages gateway.A, headers map[string]string, wantModel string, wantCalls ...string) {
		t.Helper()
		request(t, "/v1/messages", gateway.M{"model": model, "messages": messages, "max_tokens": 32}, headers, wantModel, wantCalls...)
	}
	checkCost := func(t *testing.T, expected float64) {
		t.Helper()
		rows := server.Decisions()
		raw, err := json.Marshal(rows[len(rows)-1])
		var d struct {
			CostUSD, BaselineCostUSD float64
			BaselineModelID          string
		}
		if err != nil || json.Unmarshal(raw, &d) != nil || d.BaselineModelID != "default" ||
			d.CostUSD < expected-1e-12 || d.CostUSD > expected+1e-12 || d.BaselineCostUSD != 0.00042 {
			t.Fatalf("expected cost %g against default 0.00042, got %s", expected, raw)
		}
	}
	t.Run("auto", func(t *testing.T) {
		post(t, "aios-auto", gateway.A{user}, nil, "target", "classifier", "target")
		decision := server.Decisions()[0]
		checkCost(t, 0.00023)
		if decision.Intent != "tests" || decision.ClassifierModel != "classifier" || decision.Confidence == nil || *decision.Confidence != .9 {
			t.Fatalf("missing intent decision metadata: %+v", decision)
		}
	})
	t.Run("tool continuation with history", func(t *testing.T) {
		post(t, "aios-auto", continuation, nil, "target", "target")
		checkCost(t, 0.00021)
	})
	t.Run("explicit session", func(t *testing.T) {
		headers := map[string]string{"X-Gateway-Session": "fixture-session"}
		post(t, "aios-auto", gateway.A{user}, headers, "target", "classifier", "target")
		post(t, "aios-auto", continuation[2:], headers, "target", "target")
		post(t, "aios-auto", continuation[2:], map[string]string{"X-Gateway-Session": "fixture-session", "X-Gateway-Client": "codex"}, "default", "default")
	})
	t.Run("mixed content starts a new turn", func(t *testing.T) {
		headers := map[string]string{"X-AIOS-Session": "mixed-content"}
		post(t, "aios-auto", gateway.A{user}, headers, "target", "classifier", "target")
		mixed := gateway.M{"role": "user", "content": gateway.A{
			gateway.M{"type": "tool_result", "tool_use_id": "task-1", "content": "complete"},
			gateway.M{"type": "text", "text": "uncertain probe@example.com"},
		}}
		post(t, "aios-auto", gateway.A{mixed}, headers, "default", "classifier", "default")
		post(t, "aios-auto", continuation[2:], headers, "default", "default")
	})
	t.Run("chat completions with history", func(t *testing.T) {
		request(t, "/v1/chat/completions", gateway.M{"model": "aios-auto", "messages": gateway.A{user}}, nil, "target", "classifier", "target")
		messages := gateway.A{user,
			gateway.M{"role": "assistant", "tool_calls": gateway.A{gateway.M{"id": "call_fixture", "type": "function", "function": gateway.M{"name": "fixture", "arguments": "{}"}}}},
			gateway.M{"role": "tool", "tool_call_id": "call_fixture", "content": "complete"},
		}
		request(t, "/v1/chat/completions", gateway.M{"model": "aios-auto", "messages": messages}, nil, "target", "target")
	})
	t.Run("responses continuation with explicit session", func(t *testing.T) {
		headers := map[string]string{"X-Gateway-Session": "fixture-session"}
		request(t, "/v1/responses", gateway.M{"model": "aios-auto", "input": user["content"]}, headers, "target", "classifier", "target")
		request(t, "/v1/responses", gateway.M{"model": "aios-auto", "previous_response_id": "resp_fixture", "input": gateway.A{
			gateway.M{"type": "function_call_output", "call_id": "call_fixture", "output": "complete"},
		}}, headers, "target", "target")
	})
	t.Run("explicit model", func(t *testing.T) {
		post(t, "default", gateway.A{user}, nil, "default", "default")
	})
	t.Run("explicit role", func(t *testing.T) {
		post(t, "aios-auto", gateway.A{user}, map[string]string{"X-AIOS-Role": "implementer"}, "default", "default")
	})
	t.Run("low confidence", func(t *testing.T) {
		post(t, "aios-auto", gateway.A{gateway.M{"role": "user", "content": "uncertain probe@example.com"}}, nil, "default", "classifier", "default")
	})
	t.Run("reject redirects", func(t *testing.T) {
		post(t, "aios-auto", gateway.A{gateway.M{"role": "user", "content": "redirect probe@example.com"}}, nil, "default", "classifier", "default")
	})
}
