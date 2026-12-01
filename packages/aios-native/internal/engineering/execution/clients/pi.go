package clients

import (
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// PiRPCInvocation supplies only the exact external launch profile. Harness owns
// framing, turn resets and process reuse through its existing PiSession.
func PiRPCInvocation(caller turn.LaunchContext) Invocation {
	return Invocation{Command: "pi", Args: []string{"--mode", "rpc", "--no-session"}, Caller: caller}
}

type PiResult struct {
	Text string
	JSON json.RawMessage
}

// ParsePi preserves LF framing and JavaScript value coercion. Presentation never
// replaces the original stdout protocol consumed by the workflow owner.
func ParsePi(raw string) PiResult {
	records := []j.Value{}
	unparsed := 0
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if text16.TrimSpace(line) == "" {
			continue
		}
		row, err := j.Parse([]byte(line))
		if err != nil || row.Kind != j.Object && row.Kind != j.Array {
			unparsed++
			continue
		}
		records = append(records, row)
	}
	result := j.Obj(j.Field("kind", j.Str("aios.pi-json-stream.v1")), j.Field("sessionId", j.Str("")), j.Field("sessionVersion", j.Value{Kind: j.Null}), j.Field("recordCount", j.Num(float64(len(records)))), j.Field("unparsedLineCount", j.Num(float64(unparsed))), j.Field("assistantText", j.Str("")), j.Field("toolCalls", j.Arr()), j.Field("usage", j.Value{Kind: j.Null}), j.Field("model", j.Str("")), j.Field("stopReason", j.Str("")), j.Field("errorMessage", j.Str("")), j.Field("retryCount", j.Num(0)), j.Field("aborted", j.Bool(false)), j.Field("sawSettle", j.Bool(false)))
	header, settled := false, false
	tools := []j.Value{}
	retries := 0
	for _, row := range records {
		kind := row.Get("type")
		if kind.Kind != j.String {
			continue
		}
		if kind.Text == "session" && !header {
			header = true
			result.Set("sessionId", j.Str(j.First(row.Get("id"), j.Str("")).JSString()))
			result.Set("sessionVersion", j.Coalesce(row.Get("version"), j.Value{Kind: j.Null}))
		}
		if kind.Text == "agent_settled" && !settled {
			settled = true
			result.Set("sawSettle", j.Bool(true))
			v := row.Get("aborted")
			result.Set("aborted", j.Bool(v.Kind == j.Boolean && v.Bool))
		}
		if kind.Text == "auto_retry_start" {
			retries++
		}
		message := row.Get("message")
		if message.Get("role").Kind != j.String || message.Get("role").Text != "assistant" || kind.Text != "message_end" && kind.Text != "turn_end" {
			continue
		}
		text := ""
		content := message.Get("content")
		if content.Kind == j.String {
			text = content.Text
		} else if content.Kind == j.Array {
			for _, block := range content.Items {
				if block.Kind != j.Object && block.Kind != j.Array {
					continue
				}
				if block.Get("type").Kind == j.String && block.Get("type").Text == "text" || block.Get("text").Kind == j.String {
					text += j.First(block.Get("text"), j.Str("")).JSString()
				}
				if value := block.Get("type"); value.Kind == j.String && (value.Text == "toolCall" || value.Text == "tool_use") {
					tools = append(tools, j.Str(j.First(block.Get("name"), block.Get("toolName"), j.Str("unknown")).JSString()))
				}
			}
		}
		if text != "" {
			result.Set("assistantText", j.Str(text))
		}
		if value := message.Get("usage"); value.Truthy() {
			result.Set("usage", value)
		}
		for _, key := range []string{"model", "stopReason", "errorMessage"} {
			if value := message.Get(key); value.Truthy() {
				result.Set(key, j.Str(value.JSString()))
			}
		}
	}
	result.Set("toolCalls", j.Arr(tools...))
	result.Set("retryCount", j.Num(float64(retries)))
	encoded, _ := j.Stringify(result, 0)
	return PiResult{Text: result.Get("assistantText").Text, JSON: encoded}
}
