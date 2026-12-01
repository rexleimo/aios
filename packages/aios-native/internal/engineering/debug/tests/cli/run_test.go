package cli_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
)

type blockingReader struct {
	unblock chan struct{}
}

func (b *blockingReader) Read([]byte) (int, error) {
	<-b.unblock
	return 0, io.EOF
}

func (b *blockingReader) Close() error {
	select {
	case <-b.unblock:
	default:
		close(b.unblock)
	}
	return nil
}

func TestRunHelpExitsWithoutBindingOrBlocking(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"--port", "39200", "--help"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			reader := &blockingReader{unblock: make(chan struct{})}
			defer reader.Close()
			var stdout, stderr bytes.Buffer
			done := make(chan error, 1)
			go func() {
				done <- app.Run(context.Background(), app.Invocation{
					Args:    args,
					Input:   reader,
					Output:  &stdout,
					Error:   &stderr,
					Cwd:     t.TempDir(),
					DataDir: filepath.Join(t.TempDir(), "default-data"),
				})
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("help returned error: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("help hung instead of exiting immediately")
			}
			out := stdout.String()
			if !strings.Contains(out, "Usage:") || !strings.Contains(out, "--port") || !strings.Contains(out, "--data-dir") {
				t.Fatalf("unexpected help output: %q", out)
			}
			if stderr.Len() != 0 {
				t.Fatalf("help should not start server or write stderr, got: %q", stderr.String())
			}
		})
	}
}

func TestRunDataDirFlagsForwardToStore(t *testing.T) {
	cases := []struct {
		name      string
		makeArgs  func(custom string) []string
		wantDir   func(cwd, custom string) string
		sessionID string
	}{
		{
			name:      "separate-flag",
			makeArgs:  func(custom string) []string { return []string{"--port", "0", "--data-dir", custom} },
			wantDir:   func(_ string, custom string) string { return custom },
			sessionID: "sess-sep",
		},
		{
			name:      "equals-flag",
			makeArgs:  func(custom string) []string { return []string{"--port=0", "--data-dir=" + custom} },
			wantDir:   func(_ string, custom string) string { return custom },
			sessionID: "sess-eq",
		},
		{
			name:      "relative-path-resolved-against-cwd",
			makeArgs:  func(_ string) []string { return []string{"--port", "0", "--data-dir", "rel-store"} },
			wantDir:   func(cwd, _ string) string { return filepath.Join(cwd, "rel-store") },
			sessionID: "sess-rel",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			defaultDir := filepath.Join(root, "default-unused")
			customDir := filepath.Join(root, "custom-store")
			cwd := filepath.Join(root, "work")
			if err := os.MkdirAll(cwd, 0700); err != nil {
				t.Fatal(err)
			}

			req := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"debug_hub.start_session","arguments":{"sessionId":"` + tc.sessionID + `","objective":"flag-check"}}}` + "\n"
			var stdout, stderr bytes.Buffer
			err := app.Run(context.Background(), app.Invocation{
				Args:    tc.makeArgs(customDir),
				Input:   io.NopCloser(strings.NewReader(req)),
				Output:  &stdout,
				Error:   &stderr,
				Cwd:     cwd,
				DataDir: defaultDir,
			})
			if err != nil {
				t.Fatalf("Run failed: %v (stderr=%s)", err, stderr.String())
			}

			targetDir := tc.wantDir(cwd, customDir)
			sessionFile := filepath.Join(targetDir, "sessions", tc.sessionID+".json")
			if _, statErr := os.Stat(sessionFile); statErr != nil {
				t.Fatalf("expected session file in %s: %v", sessionFile, statErr)
			}
			if _, statErr := os.Stat(defaultDir); !os.IsNotExist(statErr) {
				t.Fatalf("default data dir %s should not have been created", defaultDir)
			}
		})
	}
}

func TestRunRejectsMissingDataDirAndInvalidPort(t *testing.T) {
	for _, args := range [][]string{{"--data-dir"}, {"--data-dir="}, {"--port", "not-a-number"}} {
		var stdout, stderr bytes.Buffer
		err := app.Run(context.Background(), app.Invocation{
			Args:    args,
			Input:   io.NopCloser(strings.NewReader("")),
			Output:  &stdout,
			Error:   &stderr,
			Cwd:     t.TempDir(),
			DataDir: filepath.Join(t.TempDir(), "unused"),
		})
		if err == nil {
			t.Fatalf("expected error for args %v", args)
		}
	}
}
