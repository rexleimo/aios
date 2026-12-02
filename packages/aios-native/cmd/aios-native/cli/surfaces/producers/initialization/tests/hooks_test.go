package initialization_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/hooks"
)

func TestHookFullMergeMatrix(t *testing.T) {
	cases := []struct {
		name           string
		body           string
		claudeErr      bool
		geminiErr      bool
		previewErrOnly bool
		applyOnlyErr   bool
		claudeAction   string
		geminiAction   string
	}{
		{"absent", "", false, false, false, false, "added", "added"},
		{"invalid-json", "{broken", false, false, false, false, "added", "added"},
		{"empty", "{}", false, false, false, false, "added", "added"},
		{"other-settings", `{"user":true,"hooks":{"SessionStart":[{"command":"echo user"}]}}`, false, false, false, false, "added", "added"},
		{"top-level-save", `{"hooks":{"Stop":[{"command":"node old/ctx-agent.mjs --checkpoint-status completed","user":"keep"}]}}`, false, false, false, false, "updated", "updated"},
		{"nested-save", `{"hooks":{"Stop":[{"matcher":"Edit","extra":42,"hooks":[{"type":"custom","command":"node old/ctx-agent.mjs --save-guard","extra":"keep"},{"type":"command","command":"user"}]}]}}`, false, false, false, false, "updated", "updated"},
		{"windows-legacy", `{"hooks":{"Stop":[{"command":"echo user-stop"},{"matcher":"","hooks":[{"command":"node C:\\old\\ctx-agent.mjs --checkpoint-status completed"}]}],"PreToolUse":[{"matcher":"Edit","hooks":[{"command":"echo user-pre"}]},{"matcher":"Edit","hooks":[{"command":"bash C:\\old\\aios-rewrite.sh","timeout":42}]}],"PostToolUse":[{"command":"echo user-post"},{"command":"node C:\\old\\aios.mjs internal offload capture"}]}}`, false, false, false, false, "updated", "updated"},
		{"duplicate-owned", `{"hooks":{"Stop":[{"command":"node first/ctx-agent.mjs --save-guard"},{"command":"node second/ctx-agent.mjs --save-guard"}]}}`, false, false, false, false, "updated", "updated"},
		{"falsy-lists", `{"hooks":{"Stop":false,"PreToolUse":null,"PostToolUse":0}}`, false, false, false, false, "added", "added"},
		{"string-stop", `{"hooks":{"Stop":"😀a"}}`, false, false, false, false, "added", "added"},
		{"primitive-hooks", `{"hooks":"raw"}`, false, false, false, false, "added", "added"},
		{"array-settings", `[]`, false, false, false, false, "added", "added"},
		{"array-hooks", `{"hooks":["preserve"]}`, false, false, false, false, "added", "added"},
		{"null-settings", `null`, true, true, false, false, "", ""},
		{"number-settings", `3`, true, true, false, true, "added", "added"},
		{"boolean-settings", `false`, true, true, false, true, "added", "added"},
		{"string-settings", `"value"`, true, true, false, true, "added", "added"},
		{"noniterable-stop", `{"hooks":{"Stop":{}}}`, true, true, false, false, "", ""},
		{"noniterable-pre", `{"hooks":{"PreToolUse":{}}}`, true, false, false, false, "", "added"},
		{"noniterable-post", `{"hooks":{"PostToolUse":7}}`, true, false, false, false, "", "added"},
	}

	for _, agent := range []string{"claude", "gemini"} {
		commands := hooks.Commands{SaveGuard: "aios internal save-guard --agent " + agent}
		if agent == "claude" {
			commands.Rewrite = "aios internal rewrite"
			commands.Offload = "aios internal offload capture"
		}
		for _, c := range cases {
			for _, dry := range []bool{false, true} {
				t.Run(agent+"/"+c.name+map[bool]string{true: "/preview", false: "/apply"}[dry], func(t *testing.T) {
					wantErr := c.claudeErr
					wantAction := c.claudeAction
					if agent == "gemini" {
						wantErr = c.geminiErr
						wantAction = c.geminiAction
					}
					if dry && c.applyOnlyErr {
						wantErr = false
					}
					if dry && !wantErr {
						if wantAction == "updated" {
							wantAction = "would-update"
						} else if wantAction == "added" {
							wantAction = "would-add"
						}
					}
					raw, result, err := hooks.Render([]byte(c.body), agent, commands, dry)
					if wantErr {
						var typed *hooks.TypeError
						if !errors.As(err, &typed) || typed.Name() != "TypeError" {
							t.Fatalf("expected TypeError, got %v", err)
						}
						return
					}
					if err != nil {
						t.Fatal(err)
					}
					if result.Action != wantAction {
						t.Fatalf("hook action mismatch: got=%q want=%q (%+v)", result.Action, wantAction, result)
					}
					if dry {
						if len(raw) != 0 {
							t.Fatalf("preview produced write bytes: %s", raw)
						}
						return
					}
					if len(raw) == 0 {
						t.Fatal("apply produced empty output")
					}
					var parsed any
					if err := json.Unmarshal(raw, &parsed); err != nil {
						t.Fatalf("rendered hook output is not valid JSON: %v\n%s", err, raw)
					}
					text := string(raw)
					if c.name != "array-settings" {
						if !strings.Contains(text, commands.SaveGuard) {
							t.Fatalf("save-guard command missing from rendered hooks:\n%s", text)
						}
						if agent == "claude" && (!strings.Contains(text, commands.Rewrite) || !strings.Contains(text, commands.Offload)) {
							t.Fatalf("claude rewrite/offload commands missing:\n%s", text)
						}
					}
					if c.name == "other-settings" && (!strings.Contains(text, `"user": true`) || !strings.Contains(text, "echo user")) {
						t.Fatalf("user settings were not preserved:\n%s", text)
					}
					if c.name == "windows-legacy" && (!strings.Contains(text, "echo user-stop") || (agent == "claude" && (!strings.Contains(text, "echo user-pre") || !strings.Contains(text, "echo user-post")))) {
						t.Fatalf("user hooks were not preserved during legacy upgrade:\n%s", text)
					}
					_, again, err := hooks.Render(raw, agent, commands, false)
					if agent == "claude" && c.name != "array-settings" && (err != nil || again.Action != "skip") {
						t.Fatalf("hook idempotence lost: action=%+v err=%v", again, err)
					}
				})
			}
		}
	}
}
