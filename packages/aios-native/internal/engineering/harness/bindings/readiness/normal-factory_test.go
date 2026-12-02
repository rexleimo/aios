package readiness_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("HARNESS_VERSION_FIXTURE") == "1" {
		if len(os.Args) != 2 || os.Args[1] != "--version" {
			os.Exit(19)
		}
		raw, _ := json.Marshal(map[string]any{"args": os.Args[1:], "pid": os.Getpid()})
		if os.WriteFile(os.Getenv("HARNESS_VERSION_OBSERVATION"), raw, 0600) != nil {
			os.Exit(20)
		}
		fmt.Fprintln(os.Stdout, os.Getenv("HARNESS_VERSION_OUTPUT"))
		return
	}
	os.Exit(m.Run())
}

func TestNormalFactoryUnattendedReadinessUsesActualVersionOnlyOwner(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	for _, valid := range []bool{true, false} {
		t.Run(fmt.Sprint(valid), func(t *testing.T) {
			root := t.TempDir()
			bin := filepath.Join(root, "bin")
			os.Mkdir(bin, 0700)
			name := "pi"
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			if err := os.WriteFile(filepath.Join(bin, name), body, 0700); err != nil {
				t.Fatal(err)
			}
			version := "not-a-version"
			if valid {
				version = "pi 0.61.0"
			}
			observation := filepath.Join(root, "version-observed.json")
			env := []string{"PATH=" + bin, "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + root, "TMP=" + root, "HOME=" + root, "USERPROFILE=" + root, "HARNESS_VERSION_FIXTURE=1", "HARNESS_VERSION_OUTPUT=" + version, "HARNESS_VERSION_OBSERVATION=" + observation, "AIOS_PROJECT_STATE_DIR=" + filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY=1"}
			installation := os.Getenv("TEAM_COMPLETION_INSTALLATION")
			if installation == "" {
				installation = root
			}
			h, err := bindings.New(bindings.Config{Workspace: root, Installation: installation, Caller: execution.LaunchContext{CWD: root, Env: env}})
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			deps, err := h.Dependencies(context.Background(), harness.Options{Provider: "pi", Transport: "rpc"})
			if err != nil {
				t.Fatal(err)
			}
			defer deps.Turns.Close()
			reasons, err := deps.Host.Readiness(context.Background(), lifecycle.TurnInput{Session: "finite", Provider: "pi", Profile: "unattended", Summary: map[string]any{}})
			if err != nil {
				t.Fatal(err)
			}
			if valid && len(reasons) != 0 {
				t.Fatal("valid native version blocked", reasons)
			}
			if !valid && (len(reasons) != 1 || !strings.Contains(reasons[0], "host_unsupported")) {
				t.Fatal("invalid native version accepted", reasons)
			}
			raw, err := os.ReadFile(observation)
			if err != nil {
				t.Fatal("actual version probe not invoked", err)
			}
			var actual struct {
				Args []string
				PID  int
			}
			if json.Unmarshal(raw, &actual) != nil || actual.PID <= 0 || len(actual.Args) != 1 || actual.Args[0] != "--version" {
				t.Fatal(string(raw))
			}
			entries, _ := os.ReadDir(root)
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), "aios-execution-capture-") {
					t.Fatal("host probe capture not removed", entry.Name())
				}
			}
			t.Logf("normal factory observed version-only child pid%d; valid=%t; no turn launched; original owned capture joined/removed", actual.PID, valid)
		})
	}
}
