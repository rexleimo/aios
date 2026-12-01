// Permanent destination: internal/engineering/workflow/tests/sdk/cli_test.go.
// Draft only. Compile/run only after parent admits permanent tests and root cohort.
package workflowsdk_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	nativecli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli"
)

func TestWorkflowCLIProcessHelper(t *testing.T) {
	if os.Getenv("AIOS_WORKFLOW_SDK_CHILD") != "1" {
		return
	}
	separator := -1
	for i, arg := range os.Args {
		if arg == "--" {
			separator = i
			break
		}
	}
	if separator < 0 {
		os.Exit(2)
	}
	err := nativecli.Run(context.Background(), os.Args[separator+1:], os.Stdin, os.Stdout, os.Stderr)
	if err == nil {
		os.Exit(0)
	}
	_, _ = os.Stderr.WriteString(err.Error())
	var status interface{ ExitCode() int }
	if errors.As(err, &status) {
		os.Exit(status.ExitCode())
	}
	os.Exit(1)
}

func sdkCommand(t *testing.T, root string, args ...string) ([]byte, []byte, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	argv := append([]string{"-test.run=^TestWorkflowCLIProcessHelper$", "--"}, args...)
	cmd := exec.CommandContext(ctx, os.Args[0], argv...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "AIOS_WORKFLOW_SDK_CHILD=1", "AIOS_PROJECT_ROOT="+root)
	var output, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &diagnostic
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("HARNESS_PROCESS_FAILURE: %v", ctx.Err())
	}
	if err == nil {
		return output.Bytes(), diagnostic.Bytes(), 0
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("HARNESS_PROCESS_FAILURE: %v", err)
	}
	return output.Bytes(), diagnostic.Bytes(), exit.ExitCode()
}

func TestNativePlanStatusPublicSDK(t *testing.T) {
	root := t.TempDir()
	output, diagnostic, code := sdkCommand(t, root, "plan", "status", "--json")
	if code != 0 {
		t.Fatalf("public SDK status: exit=%d stderr=%s; want exit0", code, diagnostic)
	}
	var actual map[string]json.RawMessage
	if json.Unmarshal(output, &actual) != nil || len(actual) != 1 || string(actual["active"]) != "null" {
		t.Fatalf("public SDK status=%s; want {active:null}", output)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("read-only SDK wrote workspace: entries=%v err=%v", entries, err)
	}
}

func TestNativePlanCorruptionCompatibilitySDK(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".aios", "planning")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "active.json")
	before := []byte("{invalid-json")
	if err := os.WriteFile(file, before, 0o600); err != nil {
		t.Fatal(err)
	}
	output, diagnostic, code := sdkCommand(t, root, "plan", "status", "--json")
	var view map[string]json.RawMessage
	if code != 0 || json.Unmarshal(output, &view) != nil || len(view) != 1 || string(view["active"]) != "null" {
		t.Fatalf("source-compatible null read: exit=%d out=%s err=%s", code, output, diagnostic)
	}
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("read repaired corruption: %q %v", after, err)
	}
}
