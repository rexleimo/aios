package facts

import (
	"encoding/json"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Groupchat re-derives transcript, bound and hook facts from the actual
// groupchat result instead of trusting candidate booleans.
func Groupchat(op string, originalInputs, raw json.RawMessage) (map[string]any, error) {
	var in fixtures.GroupchatInput
	if err := text16.Unmarshal(originalInputs, &in); err != nil {
		return nil, err
	}
	var value fixtures.GroupchatResult
	if err := text16.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	fields := map[string]any{}
	want := groupchat.Normalize(groupchat.Config{MaxRounds: in.MaxRounds, Concurrency: in.Concurrency})
	fields["sourceBoundsPreserved"] = value.Normalized.MaxRounds == want.MaxRounds && value.Normalized.Concurrency == want.Concurrency
	blocked := false
	separate := true
	inline := false
	for _, entry := range value.Result.History {
		status := entry.Handoff.Status
		if status == "blocked" || status == "needs-input" {
			messages := append([]string{}, entry.Handoff.Questions...)
			messages = append(messages, entry.Handoff.Context)
			for _, question := range messages {
				if strings.Contains(question, "failed") {
					blocked = true
				}
			}
		}
		if !strings.Contains(entry.Raw, "aios.compact_packet") || status == "" {
			separate = false
		}
		if strings.Contains(entry.Raw, "INLINE-OUTPUT") {
			inline = true
		}
	}
	if len(value.Result.History) == 0 {
		separate = false
	}
	fields["blockedHandoff"] = blocked
	fields["handoffSeparateFromPacket"] = separate
	fields["inlineOutputRetained"] = inline
	delivered := in.Prompt != "" && len(value.Prompts) > 0
	for _, prompt := range value.Prompts {
		delivered = delivered && prompt == in.Prompt
	}
	fields["deliveredExecutablePrompt"] = delivered
	fields["hookOrder"] = value.HookCalls
	fields["operationRejected"] = value.Rejected
	fields["automaticReplay"] = value.ReplayAttempts > 0
	return fields, nil
}
