package shell

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecutionPreservesWorkingDirectoryAndQuotedArguments(t *testing.T) {
	cwd := filepath.Join(t.TempDir(), "working directory")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	result := Execute(context.Background(), Request{Command: fixture("print", "argument with spaces"), Cwd: cwd})
	if result.ExitCode != 0 {
		t.Fatalf("command failed: %+v", result)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(result.Stdout), &got); err != nil {
		t.Fatal(err, result.Stdout)
	}
	if !strings.EqualFold(got["cwd"], cwd) || got["value"] != "argument with spaces" {
		t.Fatalf("arguments or cwd changed: %v", got)
	}
}

func TestExecutionPreservesExitCodeAndBothStreams(t *testing.T) {
	result := Execute(context.Background(), Request{Command: fixture("stderr")})
	if result.ExitCode != 23 || result.Stdout != "stdout-value" || result.Stderr != "stderr-value" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestOutputRetentionIsBoundedWithoutBlockingTheCommand(t *testing.T) {
	result := Execute(context.Background(), Request{Command: fixture("output")})
	if result.ExitCode != 0 || !result.Truncated || len(result.Stdout)+len(result.Stderr) != OutputLimit {
		t.Fatalf("exit=%d truncated=%v bytes=%d", result.ExitCode, result.Truncated, len(result.Stdout)+len(result.Stderr))
	}
}

func TestTimeoutKillsDescendantTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	started := time.Now()
	result := Execute(context.Background(), Request{Command: fixture("tree", pidFile), Timeout: 1000})
	pid := waitPID(t, pidFile)
	if !result.TimedOut || result.ExitCode != -1 || time.Since(started) > 8*time.Second {
		t.Fatalf("timeout not enforced: %+v", result)
	}
	assertGone(t, pid)
}

func TestCancellationKillsDescendantTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan Result, 1)
	go func() { done <- Execute(ctx, Request{Command: fixture("tree", pidFile)}) }()
	pid := waitPID(t, pidFile)
	cancel()
	select {
	case result := <-done:
		if !result.Cancelled || result.ExitCode != -1 {
			t.Fatalf("cancel not reported: %+v", result)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("cancelled command did not finish")
	}
	assertGone(t, pid)
}

func TestCleanupSurvivesInitialCommandExiting(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "descendant.pid")
	result := Execute(context.Background(), Request{Command: fixture("background", pidFile), Timeout: 10000})
	pid := waitPID(t, pidFile)
	assertGone(t, pid)
	if result.TimedOut {
		t.Fatal("exited command waited until its request timeout")
	}
}
