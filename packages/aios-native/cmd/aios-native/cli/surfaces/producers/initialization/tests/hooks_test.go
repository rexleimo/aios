package initialization_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/hooks"
)

func TestOriginalHookFullMergeMatrix(t *testing.T) {
	cases := []struct{ name, body string }{
		{"absent", ""}, {"invalid-json", "{broken"}, {"empty", "{}"}, {"other-settings", `{"user":true,"hooks":{"SessionStart":[{"command":"echo user"}]}}`},
		{"top-level-save", `{"hooks":{"Stop":[{"command":"node old/ctx-agent.mjs --checkpoint-status completed","user":"keep"}]}}`},
		{"nested-save", `{"hooks":{"Stop":[{"matcher":"Edit","extra":42,"hooks":[{"type":"custom","command":"node old/ctx-agent.mjs --save-guard","extra":"keep"},{"type":"command","command":"user"}]}]}}`},
		{"windows-legacy", `{"hooks":{"Stop":[{"command":"echo user-stop"},{"matcher":"","hooks":[{"command":"node C:\\old\\ctx-agent.mjs --checkpoint-status completed"}]}],"PreToolUse":[{"matcher":"Edit","hooks":[{"command":"echo user-pre"}]},{"matcher":"Edit","hooks":[{"command":"bash C:\\old\\aios-rewrite.sh","timeout":42}]}],"PostToolUse":[{"command":"echo user-post"},{"command":"node C:\\old\\aios.mjs internal offload capture"}]}}`},
		{"duplicate-owned", `{"hooks":{"Stop":[{"command":"node first/ctx-agent.mjs --save-guard"},{"command":"node second/ctx-agent.mjs --save-guard"}]}}`},
		{"falsy-lists", `{"hooks":{"Stop":false,"PreToolUse":null,"PostToolUse":0}}`},
		{"string-stop", `{"hooks":{"Stop":"😀a"}}`}, {"primitive-hooks", `{"hooks":"raw"}`},
		{"array-settings", `[]`}, {"array-hooks", `{"hooks":["preserve"]}`},
		{"null-settings", `null`}, {"number-settings", `3`}, {"boolean-settings", `false`}, {"string-settings", `"value"`},
		{"noniterable-stop", `{"hooks":{"Stop":{}}}`}, {"noniterable-pre", `{"hooks":{"PreToolUse":{}}}`}, {"noniterable-post", `{"hooks":{"PostToolUse":7}}`},
	}
	for _, agent := range []string{"claude", "gemini"} {
		for _, c := range cases {
			for _, dry := range []bool{false, true} {
				t.Run(agent+"/"+c.name+map[bool]string{true: "/preview", false: "/apply"}[dry], func(t *testing.T) {
					root := t.TempDir()
					relative := ".claude/settings.local.json"
					if agent == "gemini" {
						relative = ".gemini/settings.json"
					}
					file := filepath.Join(root, relative)
					if c.body != "" {
						put(t, file, []byte(c.body))
					}
					want := oracle(t, map[string]any{"operation": "hooks", "workspace": root, "agent": agent, "install": filepath.Join(root, "runtime space $'quote"), "target": file, "dryRun": dry})
					commands := hooks.Commands{SaveGuard: want.Commands.SaveGuard, Rewrite: want.Commands.Rewrite, Offload: want.Commands.Offload}
					raw, result, err := hooks.Render([]byte(c.body), agent, commands, dry)
					result.Path = file
					if want.Error != nil {
						var typed *hooks.TypeError
						if !errors.As(err, &typed) {
							t.Fatalf("source error %+v became %v", want.Error, err)
						}
						if typed.Name() != want.Error.Name || typed.Error() != want.Error.Message {
							t.Fatalf("source error changed: want=%+v got=%s:%s", want.Error, typed.Name(), typed.Error())
						}
						return
					}
					if err != nil {
						t.Fatal(err)
					}
					var expected hooks.Result
					if err = json.Unmarshal(want.Result, &expected); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(result, expected) {
						t.Fatalf("hook result changed:\nwant=%+v\ngot=%+v", expected, result)
					}
					if len(raw) == 0 {
						if dry {
							if c.body == "" && want.RawBase64 != "" {
								t.Fatal("preview wrote file")
							}
						}
						return
					}
					bytesWant, err := base64.StdEncoding.DecodeString(want.RawBase64)
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(raw, bytesWant) {
						t.Fatalf("hook bytes changed:\nwant=%s\ngot=%s", bytesWant, raw)
					}
					_, again, err := hooks.Render(raw, agent, commands, false)
					if agent == "claude" && c.name != "array-settings" && err == nil && again.Action != "skip" {
						t.Fatalf("hook idempotence lost: %+v", again)
					}
				})
			}
		}
	}
}
