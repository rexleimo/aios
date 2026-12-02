package extras_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli"
)

func runCLI(args ...string) (string, string, error) {
	var stdout, stderr bytes.Buffer
	err := cli.Run(context.Background(), args, strings.NewReader(""), &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

func assertExit1(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	var status interface{ ExitCode() int }
	if !errors.As(err, &status) || status.ExitCode() != 1 {
		t.Fatalf("expected exit code 1, got %T (%v)", err, err)
	}
	if substr != "" && !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error %q to contain %q", err.Error(), substr)
	}
}

func TestProjectRootFlagValidationAndResolution(t *testing.T) {
	rootDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(rootDir, "VERSION"), []byte("1.2.3-flag\n"), 0644); err != nil {
		t.Fatalf("write VERSION: %v", err)
	}
	t.Setenv("AIOS_ROOT_DIR", "")

	t.Run("valid absolute --project-root before command", func(t *testing.T) {
		out, _, err := runCLI("--project-root", rootDir, "--version")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if strings.TrimSpace(out) != "AIOS 1.2.3-flag" {
			t.Fatalf("unexpected version output: %q", out)
		}
	})

	t.Run("valid --project-root= syntax after command", func(t *testing.T) {
		out, _, err := runCLI("--version", "--project-root="+rootDir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if strings.TrimSpace(out) != "AIOS 1.2.3-flag" {
			t.Fatalf("unexpected version output: %q", out)
		}
	})

	t.Run("valid relative --project-root resolved against CWD", func(t *testing.T) {
		parent := t.TempDir()
		sub := filepath.Join(parent, "proj")
		if err := os.MkdirAll(sub, 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(sub, "VERSION"), []byte("2.0.0-rel\n"), 0644); err != nil {
			t.Fatalf("write VERSION: %v", err)
		}
		origCWD, err := os.Getwd()
		if err != nil {
			t.Fatalf("getwd: %v", err)
		}
		if err := os.Chdir(parent); err != nil {
			t.Fatalf("chdir: %v", err)
		}
		t.Cleanup(func() { _ = os.Chdir(origCWD) })

		out, _, err := runCLI("--project-root", "proj", "--version")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if strings.TrimSpace(out) != "AIOS 2.0.0-rel" {
			t.Fatalf("unexpected version output: %q", out)
		}
	})

	t.Run("missing value fails closed with exit 1", func(t *testing.T) {
		_, _, err := runCLI("--project-root")
		assertExit1(t, err, "--project-root")
		_, _, err = runCLI("--project-root=")
		assertExit1(t, err, "--project-root")
	})

	t.Run("nonexistent directory fails closed with exit 1", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist")
		_, _, err := runCLI("--project-root", missing, "--help")
		assertExit1(t, err, "--project-root")
	})

	t.Run("file path fails closed with exit 1", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "not-a-dir.txt")
		if err := os.WriteFile(f, []byte("hi"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		_, _, err := runCLI("--project-root", f, "--help")
		assertExit1(t, err, "--project-root")
	})

	t.Run("flag after double-dash is not consumed", func(t *testing.T) {
		out, _, err := runCLI("gateway", "--help", "--", "--project-root", "/definitely/missing/path")
		if err != nil {
			t.Fatalf("expected --project-root after -- to be ignored by root parser, got %v", err)
		}
		if !strings.Contains(out, "Usage:") {
			t.Fatalf("expected gateway usage, got %q", out)
		}
	})
}

func TestAIOSProjectRootEnvFallback(t *testing.T) {
	t.Setenv("AIOS_ROOT_DIR", "")

	validDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(validDir, "VERSION"), []byte("3.1.4-env\n"), 0644); err != nil {
		t.Fatalf("write VERSION: %v", err)
	}
	t.Setenv("AIOS_PROJECT_ROOT", validDir)
	out, _, err := runCLI("--version")
	if err != nil {
		t.Fatalf("valid AIOS_PROJECT_ROOT failed: %v", err)
	}
	if strings.TrimSpace(out) != "AIOS 3.1.4-env" {
		t.Fatalf("unexpected version from AIOS_PROJECT_ROOT: %q", out)
	}

	cwdDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwdDir, "VERSION"), []byte("4.0.0-cwd\n"), 0644); err != nil {
		t.Fatalf("write VERSION: %v", err)
	}
	origCWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(cwdDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(origCWD) })

	t.Setenv("AIOS_PROJECT_ROOT", filepath.Join(t.TempDir(), "stale-deleted-dir"))
	out, _, err = runCLI("--version")
	if err != nil {
		t.Fatalf("stale AIOS_PROJECT_ROOT should fall back to CWD, got %v", err)
	}
	if strings.TrimSpace(out) != "AIOS 4.0.0-cwd" {
		t.Fatalf("expected CWD fallback version, got %q", out)
	}
}

func TestNewlyWiredGoCLICommands(t *testing.T) {
	helpCommands := []struct {
		name     string
		contains string
	}{
		{"contextdb", "Usage:"},
		{"cred", "Usage: aios cred"},
		{"gateway", "Usage:"},
		{"clients", "Usage: aios clients"},
		{"entropy-gc", "Usage: aios entropy-gc"},
		{"judgment", "Usage: aios judgment"},
	}
	for _, tc := range helpCommands {
		t.Run(tc.name+" --help", func(t *testing.T) {
			out, _, err := runCLI(tc.name, "--help")
			if err != nil {
				t.Fatalf("%s --help failed: %v", tc.name, err)
			}
			if !strings.Contains(out, tc.contains) {
				t.Fatalf("%s --help output %q missing %q", tc.name, out, tc.contains)
			}
		})
	}

	t.Run("entropy-gc off --json", func(t *testing.T) {
		out, _, err := runCLI("entropy-gc", "off", "--json")
		if err != nil {
			t.Fatalf("entropy-gc off failed: %v", err)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(out), &payload); err != nil {
			t.Fatalf("decode entropy-gc json: %v (raw=%q)", err, out)
		}
		if payload["mode"] != "off" {
			t.Fatalf("expected mode=off, got %v", payload["mode"])
		}
	})

	t.Run("judgment status enable disable", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "judgment.json")
		out, _, err := runCLI("judgment", "status", "--config", cfgPath, "--json")
		if err != nil {
			t.Fatalf("judgment status failed: %v", err)
		}
		var status map[string]any
		if err := json.Unmarshal([]byte(out), &status); err != nil {
			t.Fatalf("decode status json: %v", err)
		}
		if status["enabled"] != false {
			t.Fatalf("expected default enabled=false, got %v", status["enabled"])
		}

		out, _, err = runCLI("judgment", "enable", "typesafe", "--config", cfgPath, "--json")
		if err != nil {
			t.Fatalf("judgment enable failed: %v", err)
		}
		if !strings.Contains(out, `"action": "enable"`) {
			t.Fatalf("unexpected enable output: %q", out)
		}

		out, _, err = runCLI("judgment", "disable", "typesafe", "--config", cfgPath, "--json")
		if err != nil {
			t.Fatalf("judgment disable failed: %v", err)
		}
		if !strings.Contains(out, `"action": "disable"`) {
			t.Fatalf("unexpected disable output: %q", out)
		}
	})
}
