package compatibility_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
)

// The original OpenCode handler calls ECMAScript String.trim on its composed
// prompt. Exercise the real lower invocation and controlled external executable;
// neither a mock process nor a copied Go trim function supplies the observation.
func TestInputV3OpenCodePromptUsesECMAScriptWhitespace(t *testing.T) {
	for _, row := range []struct {
		name, input, expected string
	}{
		{"BOM", "\ufeff \tuser task\r\n", "user task"},
		{"NEL", " \t\u0085user task\u0085\r\n", "\u0085user task\u0085"},
	} {
		t.Run(row.name, func(t *testing.T) {
			caller := fixtureClient(t, "opencode")
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			result, err := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(ctx, clients.Input{Client: "opencode-cli", Prompt: row.input, Caller: caller})
			if result.Capture != nil {
				t.Cleanup(func() {
					if closeErr := result.Capture.Close(); closeErr != nil {
						t.Error(closeErr)
					}
				})
			}
			if err != nil || result.ExitCode != 0 {
				t.Fatalf("controlled OpenCode invocation failed: exit=%d err=%v", result.ExitCode, err)
			}
			if result.Capture == nil || !result.Capture.Proof.ReadersJoined || !result.Capture.Proof.InputJoined || !result.Capture.Proof.OwnedTreeGone || result.Capture.Proof.CleanupError != nil {
				t.Fatal("actual process barrier missing")
			}
			var observed struct {
				Args []string `json:"args"`
			}
			if err = json.Unmarshal([]byte(result.ProtocolOutput), &observed); err != nil {
				t.Fatal(err)
			}
			if len(observed.Args) == 0 || observed.Args[len(observed.Args)-1] != row.expected {
				t.Fatalf("original JS trim mismatch: expected=%q actualArgs=%q", row.expected, observed.Args)
			}
			t.Logf("ORIGINAL_JS_TRIM prompt=%q actual=%q ownedTreeGone=%t readersJoined=%t inputJoined=%t", row.input, observed.Args[len(observed.Args)-1], result.Capture.Proof.OwnedTreeGone, result.Capture.Proof.ReadersJoined, result.Capture.Proof.InputJoined)
		})
	}
}
