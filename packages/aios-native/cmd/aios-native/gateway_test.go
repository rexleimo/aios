package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCapabilitiesIncludesGatewayAndHelpExitsZero(t *testing.T) {
	var out bytes.Buffer
	cmds := commandRegistry(io.NopCloser(strings.NewReader("")), &out)
	if err := cmds["capabilities"].run(context.Background(), nil); err != nil {
		t.Fatalf("capabilities failed: %v", err)
	}
	var payload struct {
		Services []string `json:"services"`
		Commands []string `json:"commands"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if !slices.Contains(payload.Services, "gateway") {
		t.Fatalf("capabilities.services missing gateway: %v", payload.Services)
	}
	if !slices.Contains(payload.Commands, "gateway") {
		t.Fatalf("capabilities.commands missing gateway: %v", payload.Commands)
	}

	out.Reset()
	if err := cmds["gateway"].run(context.Background(), []string{"--help"}); err != nil {
		t.Fatalf("gateway --help failed: %v", err)
	}
	if !strings.Contains(out.String(), "Usage: aios-native gateway") {
		t.Fatalf("unexpected gateway --help output: %q", out.String())
	}
}

func TestIsDirectAIOSBinary(t *testing.T) {
	cases := []struct {
		argv0 string
		want  bool
	}{
		{"aios", true},
		{"aios.exe", true},
		{"AIOS.EXE", true},
		{filepath.Join("usr", "local", "bin", "aios"), true},
		{filepath.Join("bin", "AIOS.exe"), true},
		{"aios-native", false},
		{"aios-native.exe", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isDirectAIOSBinary(tc.argv0); got != tc.want {
			t.Errorf("isDirectAIOSBinary(%q) = %v, want %v", tc.argv0, got, tc.want)
		}
	}
}

func TestDirectAIOSEntrypointDispatch(t *testing.T) {
	installDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(installDir, "VERSION"), []byte("9.9.9-test\n"), 0644); err != nil {
		t.Fatalf("write VERSION: %v", err)
	}
	t.Setenv("AIOS_ROOT_DIR", installDir)

	runDirect := func(args ...string) (string, error) {
		var out bytes.Buffer
		cmds := commandRegistry(io.NopCloser(strings.NewReader("")), &out)
		selected, forwarded, ok := resolveEntrypoint(append([]string{"aios"}, args...), cmds)
		if !ok {
			t.Fatalf("resolveEntrypoint failed for direct aios args %v", args)
		}
		err := selected.run(context.Background(), forwarded)
		return out.String(), err
	}

	t.Run("empty args prints rootHelp", func(t *testing.T) {
		out, err := runDirect()
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if !strings.Contains(out, "Usage:") || !strings.Contains(out, "aios <command>") {
			t.Fatalf("expected rootHelp output, got %q", out)
		}
	})

	t.Run("version flag prints VERSION", func(t *testing.T) {
		out, err := runDirect("--version")
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if strings.TrimSpace(out) != "AIOS 9.9.9-test" {
			t.Fatalf("unexpected version output: %q", out)
		}
	})

	t.Run("unknown command exits 1", func(t *testing.T) {
		_, err := runDirect("definitely-unknown-cmd")
		if err == nil {
			t.Fatalf("expected error for unknown command")
		}
		var status interface{ ExitCode() int }
		if !errors.As(err, &status) || status.ExitCode() != 1 {
			t.Fatalf("expected exit code 1, got %v", err)
		}
	})

	t.Run("memo contextdb gateway help succeed", func(t *testing.T) {
		for _, sub := range []string{"memo", "contextdb", "gateway"} {
			out, err := runDirect(sub, "--help")
			if err != nil {
				t.Fatalf("aios %s --help failed: %v", sub, err)
			}
			if strings.TrimSpace(out) == "" {
				t.Fatalf("aios %s --help produced empty output", sub)
			}
		}
	})
}
