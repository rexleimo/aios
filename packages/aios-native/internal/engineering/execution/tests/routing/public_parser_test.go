package routing_test

import (
	"bytes"
	"context"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/execution"
)

// Calibrated against the unchanged real Node public entry, not usage() alone.
func TestPublicParserKeepsOriginalFailureBeforeHelpPresentation(t *testing.T) {
	for _, tc := range []struct {
		name       string
		args       []string
		diagnostic string
	}{
		{"help", []string{"--help"}, ""},
		{"empty", nil, ""},
		{"missing-prompt", []string{"--agent", "codex-cli", "--prompt", "request", "--prompt"}, "error: option '--prompt <text>' argument missing\n"},
		{"missing-agent", []string{"--agent", "codex-cli", "--prompt", "request", "--agent"}, "error: option '--agent <name>' argument missing\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output, diagnostics bytes.Buffer
			err := cli.Run(context.Background(), "ctx-agent", tc.args, &bytes.Buffer{}, &output, &diagnostics)
			if err == nil || err.Error() != "Missing required --agent" || output.Len() != 0 || diagnostics.String() != tc.diagnostic {
				t.Fatalf("public parse order changed: output=%q diagnostics=%q error=%v", output.String(), diagnostics.String(), err)
			}
		})
	}
}
