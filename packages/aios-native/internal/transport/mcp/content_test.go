package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell"
)

func TestPublicShellContentDecodesEachStreamBeforeComposition(t *testing.T) {
	stdout := string([]byte{0xff, 0xff, 'O', 0xe2, 0x82})
	stderr := string([]byte{0xac, 0xff, 0xff, 'E'})
	// Independently fixed Node Buffer results for the reviewer's byte fixture.
	outText, errText := "��O�", "���E"
	text := func(value string) map[string]string { return map[string]string{"type": "text", "text": value} }
	cases := []struct {
		name   string
		result shell.Result
		want   []map[string]string
	}{
		{"stdout", shell.Result{Stdout: stdout}, []map[string]string{text(outText)}},
		{"stderr", shell.Result{Stderr: stderr}, []map[string]string{text(""), text("[stderr] " + errText)}},
		{"normal", shell.Result{Stdout: stdout, Stderr: stderr}, []map[string]string{text(outText), text("[stderr] " + errText)}},
		{"error", shell.Result{Stdout: stdout, Stderr: stderr, ExitCode: 7}, []map[string]string{text("Exit code: 7\n" + errText + "\n" + outText)}},
		{"cancel", shell.Result{Stdout: stdout, Stderr: stderr, ExitCode: -1, Cancelled: true}, []map[string]string{text("Command cancelled by client interrupt\n" + outText + errText)}},
		{"timeout-truncated", shell.Result{Stdout: stdout, Stderr: stderr, ExitCode: -1, TimedOut: true, Truncated: true}, []map[string]string{text("Exit code: -1 (timed out)\n" + errText + "\n" + outText), text("[output truncated: retained limit is 8 MiB; command pipes were fully drained]")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"aios_shell","arguments":{"command":"fixture"}}}` + "\n"))
			var output bytes.Buffer
			if err := Serve(context.Background(), input, &output, func(context.Context, shell.Request) shell.Result { return tc.result }); err != nil {
				t.Fatal(err)
			}
			var response struct {
				Result struct {
					Content []map[string]string `json:"content"`
				} `json:"result"`
			}
			if err := json.Unmarshal(output.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(response.Result.Content, tc.want) {
				t.Fatalf("content=%q want=%q", response.Result.Content, tc.want)
			}
		})
	}
}
