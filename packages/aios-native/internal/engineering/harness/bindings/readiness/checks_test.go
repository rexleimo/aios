package readiness

import (
	"bytes"
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoopObservesWarningsAndBlocksUnusableWorktree(t *testing.T) {
	root := t.TempDir()
	var warnings bytes.Buffer
	checks := Checks{Workspace: root, Warnings: &warnings}
	in := lifecycle.TurnInput{Session: "missing-session", Resume: true, Summary: map[string]any{}}
	blocked, err := checks.Loop(context.Background(), in)
	if err != nil || len(blocked) != 0 {
		t.Fatal("warning became blocked", blocked, err)
	}
	for _, detail := range []string{"ContextDB index.json not found", "Not a git repository", "No provider specified", "Session missing-session not found"} {
		if !strings.Contains(warnings.String(), detail) {
			t.Fatal("source readiness observation skipped", detail, warnings.String())
		}
	}
	file := filepath.Join(root, ".aios/context-db/index.json")
	os.MkdirAll(filepath.Dir(file), 0700)
	os.WriteFile(file, []byte("corrupt"), 0600)
	warnings.Reset()
	in.Summary["worktree"] = map[string]any{"enabled": true}
	blocked, err = checks.Loop(context.Background(), in)
	if err != nil || len(blocked) != 1 || blocked[0] != "Worktree mode requires a git repository at rootDir." || !strings.Contains(warnings.String(), "not valid JSON") {
		t.Fatal("corrupt index/worktree facts lost", blocked, warnings.String(), err)
	}
	in.Profile = "unattended"
	if _, err = checks.Loop(context.Background(), in); err == nil || !strings.Contains(err.Error(), "canonical registered-host readiness probe required") {
		t.Fatal("unattended host-probe binding silently skipped", err)
	}
}
