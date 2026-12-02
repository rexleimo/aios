package clients

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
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

type piStreamPayload struct {
	Kind              string   `json:"kind"`
	SessionID         string   `json:"sessionId"`
	SessionVersion    any      `json:"sessionVersion"`
	RecordCount       int      `json:"recordCount"`
	UnparsedLineCount int      `json:"unparsedLineCount"`
	AssistantText     string   `json:"assistantText"`
	ToolCalls         []string `json:"toolCalls"`
	Usage             any      `json:"usage"`
	Model             string   `json:"model"`
	StopReason        string   `json:"stopReason"`
	ErrorMessage      string   `json:"errorMessage"`
	RetryCount        int      `json:"retryCount"`
	Aborted           bool     `json:"aborted"`
	SawSettle         bool     `json:"sawSettle"`
}

// ParsePi preserves LF framing and structured field extraction. Presentation never
// replaces the original stdout protocol consumed by the workflow owner.
func ParsePi(raw string) PiResult {
	var records []any
	unparsed := 0
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		var row any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			unparsed++
			continue
		}
		switch row.(type) {
		case map[string]any, []any:
			records = append(records, row)
		default:
			unparsed++
		}
	}
	out := piStreamPayload{
		Kind:              "aios.pi-json-stream.v1",
		RecordCount:       len(records),
		UnparsedLineCount: unparsed,
		ToolCalls:         []string{},
	}
	header, settled := false, false
	for _, record := range records {
		row, ok := record.(map[string]any)
		if !ok {
			continue
		}
		kind, ok := row["type"].(string)
		if !ok {
			continue
		}
		if kind == "session" && !header {
			header = true
			if id, has := row["id"]; has && piTruthy(id) {
				out.SessionID = piString(id)
			}
			if ver, has := row["version"]; has && ver != nil {
				out.SessionVersion = ver
			}
		}
		if kind == "agent_settled" && !settled {
			settled = true
			out.SawSettle = true
			aborted, _ := row["aborted"].(bool)
			out.Aborted = aborted
		}
		if kind == "auto_retry_start" {
			out.RetryCount++
		}
		message, ok := row["message"].(map[string]any)
		if !ok {
			continue
		}
		role, _ := message["role"].(string)
		if role != "assistant" || (kind != "message_end" && kind != "turn_end") {
			continue
		}
		text := ""
		switch content := message["content"].(type) {
		case string:
			text = content
		case []any:
			for _, item := range content {
				block, ok := item.(map[string]any)
				if !ok {
					continue
				}
				blockType, _ := block["type"].(string)
				_, textIsStr := block["text"].(string)
				if blockType == "text" || textIsStr {
					if tv, has := block["text"]; has && piTruthy(tv) {
						text += piString(tv)
					}
				}
				if blockType == "toolCall" || blockType == "tool_use" {
					name := "unknown"
					if nv, has := block["name"]; has && piTruthy(nv) {
						name = piString(nv)
					} else if tv, has := block["toolName"]; has && piTruthy(tv) {
						name = piString(tv)
					}
					out.ToolCalls = append(out.ToolCalls, name)
				}
			}
		}
		if text != "" {
			out.AssistantText = text
		}
		if usage, has := message["usage"]; has && piTruthy(usage) {
			out.Usage = usage
		}
		if model, has := message["model"]; has && piTruthy(model) {
			out.Model = piString(model)
		}
		if stopReason, has := message["stopReason"]; has && piTruthy(stopReason) {
			out.StopReason = piString(stopReason)
		}
		if errMsg, has := message["errorMessage"]; has && piTruthy(errMsg) {
			out.ErrorMessage = piString(errMsg)
		}
	}
	encoded, _ := json.Marshal(out)
	return PiResult{Text: out.AssistantText, JSON: encoded}
}

func piTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	default:
		return true
	}
}

func piString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			if item != nil {
				parts[i] = piString(item)
			}
		}
		return strings.Join(parts, ",")
	case map[string]any:
		return "[object Object]"
	default:
		return ""
	}
}
