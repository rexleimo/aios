package gateway

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
)

type canonBlock struct {
	Type, Text, ID, Name, ToolUseID string
	Input                           M
	IsError                         bool
}
type canonMessage struct {
	Role   string
	Blocks []canonBlock
}
type canonTool struct {
	Name, Description string
	Schema            M
}
type canonRequest struct {
	Model, System     string
	Messages          []canonMessage
	Tools             []canonTool
	MaxTokens         int
	Temperature, TopP *float64
	Stop              []string
	Stream            bool
}
type canonResponse struct {
	ID, Model, StopReason     string
	Blocks                    []canonBlock
	InputTokens, OutputTokens int
}

var (
	claudeStopOut = map[string]string{"tool": "tool_use", "length": "max_tokens"}
	chatFinishOut = map[string]string{"tool": "tool_calls", "length": "length", "filter": "content_filter"}
	chatFinishIn  = map[string]string{"tool_calls": "tool", "length": "length", "content_filter": "filter"}
	claudeStopIn  = map[string]string{"tool_use": "tool", "max_tokens": "length", "refusal": "filter"}
)

func toClaudeStop(r string) string  { return firstNonEmpty(claudeStopOut[r], "end_turn") }
func toChatFinish(r string) string  { return firstNonEmpty(chatFinishOut[r], "stop") }
func mapChatFinish(r string) string { return firstNonEmpty(chatFinishIn[r], "stop") }
func mapClaudeStop(r string) string { return firstNonEmpty(claudeStopIn[r], "stop") }

// TranslateRequest converts a JSON request map between supported protocols.
func TranslateRequest(body M, from, to registry.Protocol) (M, error) {
	if from == to {
		return cloneMap(body), nil
	}
	req, err := decodeRequest(body, from)
	if err != nil {
		return nil, err
	}
	return encodeRequest(req, to), nil
}

// TranslateResponse converts a non-streaming JSON response from upstream protocol to client protocol.
func TranslateResponse(body M, from, to registry.Protocol, clientModel string) (M, error) {
	if from == to {
		return cloneMap(body), nil
	}
	resp, err := decodeResponse(body, from)
	if err != nil {
		return nil, err
	}
	resp.Model = firstNonEmpty(clientModel, resp.Model)
	return encodeResponse(resp, to), nil
}

// FormatProtocolError produces a wire-compatible error JSON body for the client protocol.
func FormatProtocolError(proto registry.Protocol, code, message string) M {
	if proto == registry.Claude {
		return M{"type": "error", "error": M{"type": "api_error", "code": code, "message": firstNonEmpty(message, code)}}
	}
	return M{"error": M{"code": code, "message": firstNonEmpty(message, code), "type": "server_error"}}
}

func decodeRequest(body M, proto registry.Protocol) (canonRequest, error) {
	req := canonRequest{
		Model: asString(body["model"]), Stream: asBool(body["stream"]),
		Temperature: asOptFloat(body["temperature"]), TopP: asOptFloat(body["top_p"]),
		Tools: decodeTools(body["tools"], proto),
	}
	var sys []string
	addSys := func(v string) {
		if v != "" {
			sys = append(sys, v)
		}
	}
	switch proto {
	case registry.Claude:
		req.MaxTokens, req.Stop = asInt(body["max_tokens"]), asStringSlice(body["stop_sequences"])
		addSys(extractText(body["system"]))
		for _, rawMsg := range asSlice(body["messages"]) {
			m := asMap(rawMsg)
			role := "user"
			if asString(m["role"]) == "assistant" {
				role = "assistant"
			}
			if blocks := decodeClaudeBlocks(m["content"]); len(blocks) > 0 {
				req.Messages = append(req.Messages, canonMessage{Role: role, Blocks: blocks})
			}
		}
	case registry.Chat:
		req.MaxTokens, req.Stop = max(asInt(body["max_tokens"]), asInt(body["max_completion_tokens"])), asStringSlice(body["stop"])
		for _, rawMsg := range asSlice(body["messages"]) {
			m := asMap(rawMsg)
			switch asString(m["role"]) {
			case "system", "developer":
				addSys(extractText(m["content"]))
			case "tool":
				req.Messages = append(req.Messages, canonMessage{Role: "user", Blocks: []canonBlock{{Type: "tool_result", ToolUseID: asString(m["tool_call_id"]), Text: extractText(m["content"])}}})
			case "assistant":
				if blocks := decodeChatAssistant(m); len(blocks) > 0 {
					req.Messages = append(req.Messages, canonMessage{Role: "assistant", Blocks: blocks})
				}
			default:
				req.Messages = append(req.Messages, canonMessage{Role: "user", Blocks: []canonBlock{{Type: "text", Text: extractText(m["content"])}}})
			}
		}
	case registry.Responses:
		req.MaxTokens = asInt(body["max_output_tokens"])
		addSys(asString(body["instructions"]))
		if s, ok := body["input"].(string); ok {
			req.Messages = append(req.Messages, canonMessage{Role: "user", Blocks: []canonBlock{{Type: "text", Text: s}}})
		}
		for _, rawItem := range asSlice(body["input"]) {
			item := asMap(rawItem)
			switch asString(item["type"]) {
			case "function_call":
				req.Messages = append(req.Messages, canonMessage{Role: "assistant", Blocks: []canonBlock{{Type: "tool_use", ID: firstNonEmpty(asString(item["call_id"]), asString(item["id"])), Name: asString(item["name"]), Input: parseJSONObj(asString(item["arguments"]))}}})
			case "function_call_output":
				req.Messages = append(req.Messages, canonMessage{Role: "user", Blocks: []canonBlock{{Type: "tool_result", ToolUseID: asString(item["call_id"]), Text: extractText(item["output"])}}})
			default:
				role, txt := asString(item["role"]), extractText(item["content"])
				if role == "system" || role == "developer" {
					addSys(txt)
				} else {
					if role != "assistant" {
						role = "user"
					}
					req.Messages = append(req.Messages, canonMessage{Role: role, Blocks: []canonBlock{{Type: "text", Text: txt}}})
				}
			}
		}
	default:
		return canonRequest{}, &RouteError{Code: "UNSUPPORTED_PROTOCOL", Message: fmt.Sprintf("unsupported source protocol %q", proto), Status: http.StatusBadRequest}
	}
	req.System = strings.Join(sys, "\n")
	return req, nil
}

func encodeRequest(req canonRequest, proto registry.Protocol) M {
	out := M{"model": req.Model, "stream": req.Stream}
	if req.Temperature != nil {
		out["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		out["top_p"] = *req.TopP
	}
	if tools := encodeTools(req.Tools, proto); len(tools) > 0 {
		out["tools"] = tools
	}
	switch proto {
	case registry.Claude:
		if req.System != "" {
			out["system"] = req.System
		}
		out["max_tokens"] = 4096
		if req.MaxTokens > 0 {
			out["max_tokens"] = req.MaxTokens
		}
		if len(req.Stop) > 0 {
			out["stop_sequences"] = req.Stop
		}
		msgs := make(A, 0, len(req.Messages))
		for _, m := range req.Messages {
			if len(m.Blocks) == 1 && m.Blocks[0].Type == "text" {
				msgs = append(msgs, M{"role": m.Role, "content": m.Blocks[0].Text})
				continue
			}
			blocks := make(A, 0, len(m.Blocks))
			for _, b := range m.Blocks {
				if b.Type == "tool_use" {
					blocks = append(blocks, M{"type": "tool_use", "id": b.ID, "name": b.Name, "input": nonNilMap(b.Input)})
				} else if b.Type == "tool_result" {
					blocks = append(blocks, M{"type": "tool_result", "tool_use_id": b.ToolUseID, "content": b.Text})
				} else {
					blocks = append(blocks, M{"type": "text", "text": b.Text})
				}
			}
			msgs = append(msgs, M{"role": m.Role, "content": blocks})
		}
		out["messages"] = msgs
	case registry.Responses:
		if req.System != "" {
			out["instructions"] = req.System
		}
		if req.MaxTokens > 0 {
			out["max_output_tokens"] = req.MaxTokens
		}
		items := make(A, 0, len(req.Messages))
		for _, m := range req.Messages {
			for _, b := range m.Blocks {
				if b.Type == "tool_use" {
					items = append(items, M{"type": "function_call", "call_id": b.ID, "name": b.Name, "arguments": marshalJSONObj(b.Input)})
				} else if b.Type == "tool_result" {
					items = append(items, M{"type": "function_call_output", "call_id": b.ToolUseID, "output": b.Text})
				} else {
					pt := "input_text"
					if m.Role == "assistant" {
						pt = "output_text"
					}
					items = append(items, M{"type": "message", "role": m.Role, "content": A{M{"type": pt, "text": b.Text}}})
				}
			}
		}
		out["input"] = items
	default:
		if req.MaxTokens > 0 {
			out["max_tokens"] = req.MaxTokens
		}
		if len(req.Stop) > 0 {
			out["stop"] = req.Stop
		}
		msgs := make(A, 0, len(req.Messages)+1)
		if req.System != "" {
			msgs = append(msgs, M{"role": "system", "content": req.System})
		}
		for _, m := range req.Messages {
			if m.Role == "assistant" {
				msgs = append(msgs, encodeChatAssistant(m.Blocks))
				continue
			}
			for _, b := range m.Blocks {
				if b.Type == "tool_result" {
					msgs = append(msgs, M{"role": "tool", "tool_call_id": b.ToolUseID, "content": b.Text})
				} else {
					msgs = append(msgs, M{"role": "user", "content": b.Text})
				}
			}
		}
		out["messages"] = msgs
	}
	return out
}

func decodeResponse(body M, proto registry.Protocol) (canonResponse, error) {
	resp := canonResponse{ID: asString(body["id"]), Model: asString(body["model"]), StopReason: "stop"}
	u := asMap(body["usage"])
	switch proto {
	case registry.Claude:
		resp.Blocks, resp.StopReason = decodeClaudeBlocks(body["content"]), mapClaudeStop(asString(body["stop_reason"]))
		resp.InputTokens, resp.OutputTokens = asInt(u["input_tokens"]), asInt(u["output_tokens"])
	case registry.Responses:
		for _, rawItem := range asSlice(body["output"]) {
			item := asMap(rawItem)
			if asString(item["type"]) == "function_call" {
				resp.Blocks = append(resp.Blocks, canonBlock{Type: "tool_use", ID: firstNonEmpty(asString(item["call_id"]), asString(item["id"])), Name: asString(item["name"]), Input: parseJSONObj(asString(item["arguments"]))})
				resp.StopReason = "tool"
			} else if asString(item["type"]) == "message" {
				if txt := extractText(item["content"]); txt != "" {
					resp.Blocks = append(resp.Blocks, canonBlock{Type: "text", Text: txt})
				}
			}
		}
		if asString(body["status"]) == "incomplete" {
			resp.StopReason = "length"
		}
		resp.InputTokens, resp.OutputTokens = asInt(u["input_tokens"]), asInt(u["output_tokens"])
	case registry.Chat:
		if choices := asSlice(body["choices"]); len(choices) > 0 {
			ch := asMap(choices[0])
			resp.Blocks, resp.StopReason = decodeChatAssistant(asMap(ch["message"])), mapChatFinish(asString(ch["finish_reason"]))
		}
		resp.InputTokens, resp.OutputTokens = asInt(u["prompt_tokens"]), asInt(u["completion_tokens"])
	default:
		return canonResponse{}, &RouteError{Code: "INVALID_UPSTREAM_RESPONSE", Message: "unsupported upstream response protocol", Status: http.StatusBadGateway}
	}
	return resp, nil
}

func encodeResponse(resp canonResponse, proto registry.Protocol) M {
	id := firstNonEmpty(resp.ID, fmt.Sprintf("gw_%d", time.Now().UnixNano()))
	switch proto {
	case registry.Claude:
		content := make(A, 0, len(resp.Blocks))
		for _, b := range resp.Blocks {
			if b.Type == "tool_use" {
				content = append(content, M{"type": "tool_use", "id": b.ID, "name": b.Name, "input": nonNilMap(b.Input)})
			} else {
				content = append(content, M{"type": "text", "text": b.Text})
			}
		}
		return M{"id": id, "type": "message", "role": "assistant", "model": resp.Model, "content": content, "stop_reason": toClaudeStop(resp.StopReason), "usage": M{"input_tokens": resp.InputTokens, "output_tokens": resp.OutputTokens}}
	case registry.Responses:
		output := make(A, 0, len(resp.Blocks))
		for i, b := range resp.Blocks {
			if b.Type == "tool_use" {
				output = append(output, M{"id": fmt.Sprintf("fc_%d", i), "type": "function_call", "status": "completed", "call_id": b.ID, "name": b.Name, "arguments": marshalJSONObj(b.Input)})
			} else {
				output = append(output, M{"id": fmt.Sprintf("msg_%d", i), "type": "message", "status": "completed", "role": "assistant", "content": A{M{"type": "output_text", "text": b.Text, "annotations": A{}}}})
			}
		}
		status := "completed"
		if resp.StopReason == "length" {
			status = "incomplete"
		}
		return M{"id": id, "object": "response", "created_at": time.Now().Unix(), "status": status, "model": resp.Model, "output": output, "usage": M{"input_tokens": resp.InputTokens, "output_tokens": resp.OutputTokens, "total_tokens": resp.InputTokens + resp.OutputTokens}}
	default:
		return M{"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": resp.Model, "choices": A{M{"index": 0, "message": encodeChatAssistant(resp.Blocks), "finish_reason": toChatFinish(resp.StopReason)}}, "usage": M{"prompt_tokens": resp.InputTokens, "completion_tokens": resp.OutputTokens, "total_tokens": resp.InputTokens + resp.OutputTokens}}
	}
}

func decodeTools(raw any, proto registry.Protocol) []canonTool {
	var out []canonTool
	for _, item := range asSlice(raw) {
		t, key := asMap(item), "parameters"
		if proto == registry.Chat {
			t = asMap(t["function"])
		} else if proto == registry.Claude {
			key = "input_schema"
		}
		out = append(out, canonTool{Name: asString(t["name"]), Description: asString(t["description"]), Schema: asMapOrEmpty(t[key])})
	}
	return out
}

func encodeTools(tools []canonTool, proto registry.Protocol) A {
	out := make(A, 0, len(tools))
	for _, t := range tools {
		switch proto {
		case registry.Claude:
			out = append(out, M{"name": t.Name, "description": t.Description, "input_schema": t.Schema})
		case registry.Responses:
			out = append(out, M{"type": "function", "name": t.Name, "description": t.Description, "parameters": t.Schema})
		default:
			out = append(out, M{"type": "function", "function": M{"name": t.Name, "description": t.Description, "parameters": t.Schema}})
		}
	}
	return out
}

func decodeChatAssistant(m M) []canonBlock {
	var blocks []canonBlock
	if txt := extractText(m["content"]); txt != "" {
		blocks = append(blocks, canonBlock{Type: "text", Text: txt})
	}
	for _, rawCall := range asSlice(m["tool_calls"]) {
		c, fn := asMap(rawCall), asMap(asMap(rawCall)["function"])
		blocks = append(blocks, canonBlock{Type: "tool_use", ID: asString(c["id"]), Name: asString(fn["name"]), Input: parseJSONObj(asString(fn["arguments"]))})
	}
	return blocks
}

func encodeChatAssistant(blocks []canonBlock) M {
	var textParts []string
	var toolCalls A
	for _, b := range blocks {
		if b.Type == "tool_use" {
			toolCalls = append(toolCalls, M{"id": b.ID, "type": "function", "function": M{"name": b.Name, "arguments": marshalJSONObj(b.Input)}})
		} else if b.Text != "" {
			textParts = append(textParts, b.Text)
		}
	}
	msg := M{"role": "assistant", "content": any(nil)}
	if joined := strings.Join(textParts, ""); joined != "" {
		msg["content"] = joined
	}
	if len(toolCalls) > 0 {
		msg["tool_calls"] = toolCalls
	}
	return msg
}

func decodeClaudeBlocks(raw any) []canonBlock {
	if s, ok := raw.(string); ok {
		return []canonBlock{{Type: "text", Text: s}}
	}
	var out []canonBlock
	for _, item := range asSlice(raw) {
		b := asMap(item)
		if t := asString(b["type"]); t == "text" {
			out = append(out, canonBlock{Type: "text", Text: asString(b["text"])})
		} else if t == "tool_use" {
			out = append(out, canonBlock{Type: "tool_use", ID: asString(b["id"]), Name: asString(b["name"]), Input: asMapOrEmpty(b["input"])})
		} else if t == "tool_result" {
			out = append(out, canonBlock{Type: "tool_result", ToolUseID: asString(b["tool_use_id"]), Text: extractText(b["content"]), IsError: asBool(b["is_error"])})
		}
	}
	return out
}
