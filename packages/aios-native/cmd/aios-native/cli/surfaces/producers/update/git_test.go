package update_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	u "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/update"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func gitExecutable(t *testing.T) string {
	t.Helper()
	if exe := os.Getenv("LIFECYCLE_GIT_PATH"); exe != "" {
		return exe
	}
	exe, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git executable not found on PATH: %v", err)
	}
	return exe
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	exe := gitExecutable(t)
	var out, stderr bytes.Buffer
	child, err := native.StartOwned(context.Background(), native.Spec{Path: exe, Args: args, Cwd: root, Env: os.Environ()}, nil, &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	r, waitErr := child.Wait()
	closeErr := child.Close()
	if waitErr != nil || closeErr != nil || r.ChildExit != 0 || !r.ReadersJoined || !r.InputJoined || !r.OwnedTreeGone {
		t.Fatalf("git %v: %+v %v %v %s %s", args, r, waitErr, closeErr, out.String(), stderr.String())
	}
}
func commit(t *testing.T, root, message string) {
	t.Helper()
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=fixture@example.invalid", "-c", "user.name=Fixture", "commit", "-m", message)
}
func TestGitSourceUpdateUsesLocalRemoteAndFreshAuthenticatedRuntime(t *testing.T) {
	f := setup(t, "9.0.0", artifact(t, "9.0.0"), false)
	git(t, f.install, "init", "-b", "main")
	git(t, f.install, "config", "core.autocrlf", "false")
	commit(t, f.install, "initial")
	remote := filepath.Join(f.root, "remote.git")
	git(t, f.root, "init", "--bare", remote)
	git(t, f.install, "remote", "add", "origin", remote)
	git(t, f.install, "push", "-u", "origin", "main")
	upstream := filepath.Join(f.root, "upstream")
	git(t, f.root, "clone", "-c", "core.autocrlf=false", "-b", "main", remote, upstream)
	write(t, filepath.Join(upstream, "VERSION"), []byte("2.0.0\n"))
	commit(t, upstream, "upgrade")
	git(t, upstream, "push", "origin", "main")
	env := append(os.Environ(), "EXPECT_BOUND_ROOT=1", "AIOS_ROOT_DIR=stale")
	service := u.New(u.Config{Releases: f.source, Transport: f.source, ProjectRoot: f.root, Environment: env, GitExecutable: gitExecutable(t)})
	if err := service.Apply(context.Background(), f.install, l.Options{Components: []string{"skills"}}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(f.install, "VERSION"))
	if err != nil || string(raw) != "2.0.0\n" {
		t.Fatalf("actual git source not updated: %q %v", raw, err)
	}
	if _, err = os.Stat(filepath.Join(f.install, "post-installed")); err != nil {
		t.Fatal("fresh component continuation absent", err)
	}
	assertPreserved(t, f.install)
}
func TestDirtyGitSourceKeepsLocalChangesAndStillUpdatesComponents(t *testing.T) {
	f := setup(t, "9.0.0", artifact(t, "9.0.0"), false)
	git(t, f.install, "init", "-b", "main")
	git(t, f.install, "config", "core.autocrlf", "false")
	commit(t, f.install, "initial")
	write(t, filepath.Join(f.install, "user-note"), []byte("retain this local change\n"))
	var out bytes.Buffer
	service := u.New(u.Config{Releases: f.source, Transport: f.source, ProjectRoot: f.root, Environment: append(os.Environ(), "EXPECT_BOUND_ROOT=1"), GitExecutable: gitExecutable(t), Output: &out})
	if err := service.Apply(context.Background(), f.install, l.Options{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(f.install, "user-note"))
	if err != nil || string(raw) != "retain this local change\n" {
		t.Fatal("dirty work lost", err)
	}
	version, _ := os.ReadFile(filepath.Join(f.install, "VERSION"))
	if string(version) != "1.0.0\n" {
		t.Fatal("dirty source upgraded")
	}
	if _, err = os.Stat(filepath.Join(f.install, "post-installed")); err != nil {
		t.Fatal("component continuation absent", err)
	}
	if out.Len() == 0 {
		t.Fatal("dirty skip warning lost")
	}
	assertPreserved(t, f.install)
}
