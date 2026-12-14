package compression_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/compression"
)

func TestMain(m *testing.M) {
	if os.Getenv("COMPRESSION_TOOL_FIXTURE") == "1" {
		name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
		if file := os.Getenv("COMPRESSION_CAPTURE_LOG"); file != "" {
			f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
			if err != nil {
				os.Exit(70)
			}
			raw, _ := json.Marshal(map[string]any{"command": name, "args": os.Args[1:]})
			f.Write(append(raw, '\n'))
			f.Close()
		}
		if len(os.Args) > 1 && os.Args[1] == "--version" {
			switch name {
			case "rtk":
				os.Stdout.WriteString("rtk 0.99.0\n")
			case "headroom":
				os.Stdout.WriteString("headroom 0.32.0\n")
			case "python3":
				os.Stdout.WriteString("Python 3.12.0\n")
			case "uv", "pipx":
				os.Stdout.WriteString(name + " 1.0.0\n")
			}
			os.Exit(0)
		}
		if name == "rtk" && len(os.Args) > 1 && os.Args[1] == "init" {
			os.Exit(0)
		}
		if name == "rtk" && len(os.Args) > 1 && os.Args[1] == "slow-probe" {
			time.Sleep(3 * time.Second)
			os.Exit(0)
		}
		os.Exit(7)
	}
	os.Exit(m.Run())
}
func TestNativeToolDetectionAndRTKInitializationUseRealOwnedChildren(t *testing.T) {
	root := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err = os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rtk", "headroom", "python3", "uv", "pipx"} {
		if err = os.WriteFile(filepath.Join(bin, name+".exe"), raw, 0700); err != nil {
			t.Fatal(err)
		}
	}
	env := map[string]string{}
	for _, pair := range os.Environ() {
		if key, value, ok := strings.Cut(pair, "="); ok {
			if strings.EqualFold(key, "PATH") {
				env["PATH"] = bin + ";" + value
			} else {
				env[key] = value
			}
		}
	}
	env["COMPRESSION_TOOL_FIXTURE"] = "1"
	log := filepath.Join(root, "calls.jsonl")
	env["COMPRESSION_CAPTURE_LOG"] = log
	home := filepath.Join(root, "home")
	if err = os.MkdirAll(filepath.Join(home, ".codex/skills/caveman"), 0700); err != nil {
		t.Fatal(err)
	}
	service, err := c.New(c.Config{Home: home, Workspace: root, Environment: env})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Ensure(context.Background(), c.Options{Agents: []string{"codex", "claude"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.RTK != "installed" || result.Caveman != "installed" || result.Headroom != "unsupported-version" {
		t.Fatal(result)
	}
	captures, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	inits := []string{}
	for _, line := range strings.Split(strings.TrimSpace(string(captures)), "\n") {
		var call struct {
			Command string
			Args    []string
		}
		if err = json.Unmarshal([]byte(line), &call); err != nil {
			t.Fatal(err)
		}
		if call.Command == "rtk" && len(call.Args) > 0 && call.Args[0] == "init" {
			inits = append(inits, strings.Join(call.Args, " "))
		}
	}
	if strings.Join(inits, ",") != "init -g --codex,init -g" {
		t.Fatal("actual RTK argv changed", inits)
	}
	executor := c.NativeExecutor{Environment: env, Workspace: root}
	capture, err := executor.Capture(context.Background(), "rtk", []string{"controlled-failure"}, 5*time.Second)
	if err != nil || capture.Status != 7 {
		t.Fatal("nonzero child exit became owner error or success", capture, err)
	}
}

func TestNativeCaptureMarksPerProbeTimeoutWithoutOwnerError(t *testing.T) {
	root := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err = os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(bin, "rtk.exe"), raw, 0700); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for _, pair := range os.Environ() {
		if key, value, ok := strings.Cut(pair, "="); ok {
			if strings.EqualFold(key, "PATH") {
				env["PATH"] = bin + ";" + value
			} else {
				env[key] = value
			}
		}
	}
	env["COMPRESSION_TOOL_FIXTURE"] = "1"

	executor := c.NativeExecutor{Environment: env, Workspace: root}
	capture, err := executor.Capture(context.Background(), "rtk", []string{"slow-probe"}, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("expected nil error on per-probe timeout, got %v", err)
	}
	if !capture.TimedOut || !capture.Started || capture.Status != -1 {
		t.Fatalf("expected TimedOut=true Started=true Status=-1, got %+v", capture)
	}
}

func TestNativeCaptureMissingToolInEmptyPathReturnsImmediatelyWithoutTimeout(t *testing.T) {
	executor := c.NativeExecutor{Environment: map[string]string{"PATH": ""}, Workspace: t.TempDir()}
	start := time.Now()
	capture, err := executor.Capture(context.Background(), "rtk", []string{"--version"}, 5*time.Second)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if capture.TimedOut {
		t.Fatal("expected TimedOut to be false")
	}
	if capture.Started {
		t.Fatal("expected Started to be false")
	}
	if capture.Status != -1 {
		t.Fatalf("expected Status -1, got %d", capture.Status)
	}
	if elapsed := time.Since(start); elapsed >= 2*time.Second {
		t.Fatalf("expected execution under 2s, took %v", elapsed)
	}
}
