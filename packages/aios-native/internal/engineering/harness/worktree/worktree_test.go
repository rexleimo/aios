package worktree

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}
func repository(t *testing.T) (string, NativeGit) {
	t.Helper()
	root := t.TempDir()
	env := append([]string{}, os.Environ()...)
	env = append(env, "HOME="+root, "USERPROFILE="+root, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+filepath.Join(root, "empty-config"))
	g := NativeGit{Env: env}
	for _, args := range [][]string{{"init"}, {"-c", "user.name=Synthetic", "-c", "user.email=synthetic@example.invalid", "commit", "--allow-empty", "-m", "Synthetic baseline"}} {
		if _, err := g.Run(context.Background(), root, args...); err != nil {
			t.Fatal(err)
		}
	}
	return root, g
}
func TestOwnedWorktreeJoinsGitThenCleansItsOwnUnchangedTree(t *testing.T) {
	root, g := repository(t)
	m := NewManager(g, t.TempDir())
	tree, err := m.Prepare(context.Background(), root, Options{Enabled: true, Session: "synthetic", BaseRef: "HEAD"})
	if err != nil {
		t.Fatal(err)
	}
	if tree.InitialHead == "" || tree.Path == "" {
		t.Fatal(tree)
	}
	final, err := m.Finalize(context.Background(), root, tree, FinalizeOptions{Status: "done", PreserveOnChange: true})
	if err != nil {
		t.Fatal(err)
	}
	if final.Preserved || final.Path != "" || final.CleanupReason != "no-output" {
		t.Fatal(final)
	}
	if _, err = os.Stat(tree.WorkspacePath); !os.IsNotExist(err) {
		t.Fatal("owned clean sandbox retained", err)
	}
}
func TestChangedAndRecoveredWorktreeNeverGainsDeletionAuthority(t *testing.T) {
	root, g := repository(t)
	m := NewManager(g, t.TempDir())
	tree, err := m.Prepare(context.Background(), root, Options{Enabled: true, Session: "synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(tree.Path, "changed.txt"), []byte("synthetic uncommitted work"), 0600); err != nil {
		t.Fatal(err)
	}
	final, err := m.Finalize(context.Background(), root, tree, FinalizeOptions{Status: "done", PreserveOnChange: true})
	if err != nil || !final.Preserved || final.CleanupReason != "changes-detected" {
		t.Fatal(final, err)
	}
	replacement := NewManager(g, t.TempDir())
	final, err = replacement.Finalize(context.Background(), root, tree, FinalizeOptions{Status: "done", ForceCleanup: true})
	if err != nil || !final.Preserved || final.CleanupReason != "owned-worktree-handle-unavailable" {
		t.Fatal(final, err)
	}
	if _, err = os.Stat(filepath.Join(tree.Path, "changed.txt")); err != nil {
		t.Fatal("recovered path authorized deletion", err)
	}
}
