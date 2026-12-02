package routing_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
)

func TestOriginalWindowsLaunchersActualBytesAndOwnedLifetime(t *testing.T) {
	root := t.TempDir()
	spacedDir := filepath.Join(root, "dir with spaces")
	if err := os.MkdirAll(spacedDir, 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmdScript := filepath.Join(spacedDir, "echo-shim.cmd")
	if err := os.WriteFile(cmdScript, []byte("@echo off\r\necho CMD_OUT:%~1\r\necho CMD_ERR 1>&2\r\nexit /b 3\r\n"), 0700); err != nil {
		t.Fatal(err)
	}
	batScript := filepath.Join(spacedDir, "ok-shim.bat")
	if err := os.WriteFile(batScript, []byte("@echo off\r\necho BAT_OK:%~1\r\nexit /b 0\r\n"), 0700); err != nil {
		t.Fatal(err)
	}
	baseEnv := []string{}
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		if !strings.EqualFold(key, "PATH") {
			baseEnv = append(baseEnv, pair)
		}
	}
	baseEnv = append(baseEnv, "PATH="+spacedDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	cases := []struct {
		name           string
		command        string
		args           []string
		env            []string
		wantExit       int
		wantStdoutPart string
		wantStderrPart string
	}{
		{
			name:           "exe-direct",
			command:        exe,
			args:           []string{"--flag", "value with spaces"},
			env:            append(append([]string{}, baseEnv...), "EXEC_ROUTING_FIXTURE=1", "EXEC_FIXTURE_STDOUT=EXE_RAW", "EXEC_FIXTURE_STDERR=EXE_DIAG", "EXEC_FIXTURE_EXIT=5"),
			wantExit:       5,
			wantStdoutPart: "EXE_RAW",
			wantStderrPart: "EXE_DIAG",
		},
		{
			name:           "cmd-launcher",
			command:        "echo-shim.cmd",
			args:           []string{"hello world"},
			env:            baseEnv,
			wantExit:       3,
			wantStdoutPart: "CMD_OUT:hello world",
			wantStderrPart: "CMD_ERR",
		},
		{
			name:           "bat-launcher",
			command:        "ok-shim.bat",
			args:           []string{"alpha"},
			env:            baseEnv,
			wantExit:       0,
			wantStdoutPart: "BAT_OK:alpha",
		},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			got, err := (clients.NativeProcess{}).Capture(context.Background(), clients.Invocation{
				Command: item.command,
				Args:    item.args,
				Caller:  turn.LaunchContext{CWD: root, Env: item.env},
			})
			if got.Capture != nil {
				defer func() {
					if closeErr := got.Capture.Close(); closeErr != nil {
						t.Error(closeErr)
					}
				}()
			}
			if err != nil || got.ExitCode != item.wantExit || !strings.Contains(got.ProtocolOutput, item.wantStdoutPart) || !strings.Contains(got.Diagnostics, item.wantStderrPart) {
				t.Fatalf("launcher mismatch: exit=%d stdout=%q stderr=%q err=%v", got.ExitCode, got.ProtocolOutput, got.Diagnostics, err)
			}
			if got.Capture == nil || !got.Capture.Proof.ReadersJoined || !got.Capture.Proof.InputJoined || !got.Capture.Proof.OwnedTreeGone || got.Capture.Proof.CleanupError != nil {
				t.Fatalf("actual child resources not joined: %+v", got.Capture)
			}
		})
	}
}
