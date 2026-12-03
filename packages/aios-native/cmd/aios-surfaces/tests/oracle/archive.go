// Package oracle materializes legacy source for compatibility tests.
package oracle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This is the v8.2.1 Windows release commit used by the captured fixtures.
const revision = "ffc96b9fc97cbbd103da10e00d984b5ce3cf2fe5"

func Materialize(t *testing.T) string {
	t.Helper()
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("Locate Git checkout for legacy oracle: %v", err)
	}
	repository := strings.TrimSpace(string(top))
	root := t.TempDir()
	archive(t, repository, revision, root, "scripts", "src", "config", "client-sources", "skill-sources", "package.json", "VERSION")

	gitlink, err := exec.Command("git", "-C", repository, "rev-parse", revision+":rex-harness").Output()
	if err != nil {
		t.Fatalf("Locate legacy Rex gitlink: %v", err)
	}
	rex := filepath.Join(root, "rex-harness")
	if err := os.Mkdir(rex, 0700); err != nil {
		t.Fatal(err)
	}
	archive(t, filepath.Join(repository, "rex-harness"), strings.TrimSpace(string(gitlink)), rex)
	// The legacy YAML editor uses the same lockfile-pinned yaml package as the
	// candidate. Copy only that dependency so the fixture needs no network.
	yaml := filepath.Join(repository, "node_modules", "yaml")
	if err := os.CopyFS(filepath.Join(root, "node_modules", "yaml"), os.DirFS(yaml)); err != nil {
		t.Fatalf("Materialize the installed YAML dependency (run npm ci): %v", err)
	}
	return root
}

func archive(t *testing.T, repository, commit, destination string, paths ...string) {
	t.Helper()
	tarball := filepath.Join(t.TempDir(), "source.tar")
	args := append([]string{"-C", repository, "-c", "core.autocrlf=false", "-c", "core.eol=lf", "archive", "--format=tar", "--output=" + tarball, commit}, paths...)
	if output, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("Archive legacy oracle %s: %v\n%s", commit, err, output)
	}
	if output, err := exec.Command("tar", "-xf", tarball, "-C", destination).CombinedOutput(); err != nil {
		t.Fatalf("Extract legacy oracle: %v\n%s", err, output)
	}
}
