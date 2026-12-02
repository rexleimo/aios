package lifecycle_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces"
	state "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/install-state"
)

// These tests exercise default composition through the public command API.
// They qualify skill effects and failure boundaries only; missing peer owners
// remain missing and do not qualify full setup, init, doctor or update.
func defaultSkillFixture(t *testing.T) (cli.Config, string, string) {
	t.Helper()
	base := t.TempDir()
	install, project, home := filepath.Join(base, "install"), filepath.Join(base, "project"), filepath.Join(base, "home")
	for _, dir := range []string{install, project, home} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(base, "state"))
	put(t, install, "config/skills-sync-manifest.json", `{"generatedRoots":{"codex":".codex/skills"},"skills":[{"relativeSkillPath":"example","installCatalogName":"example","repoTargets":["codex"],"clients":["codex"],"scopes":["global","project"]}]}`)
	put(t, install, "skill-sources/example/SKILL.md", "---\nname: example\ndescription: fixture\n---\nsource body\n")
	put(t, install, "skill-sources/example/guide.txt", "base\n")
	put(t, install, "skill-sources/example/clients/codex/guide.txt", "overlay\n")
	return cli.Config{InstallRoot: install, ProjectRoot: project, Output: new(bytes.Buffer), Error: new(bytes.Buffer)}, project, filepath.Join(project, ".codex/skills/example")
}

func TestDefaultSetupInstallsActualSkillsBeforeMissingRexAndKeepsProgressUncommitted(t *testing.T) {
	c, project, target := defaultSkillFixture(t)
	err := cli.Run(context.Background(), "setup", []string{"--components", "skills", "--client", "codex", "--scope", "project"}, c)
	if err == nil || !strings.Contains(err.Error(), "canonical Rex client projection owner unavailable") {
		t.Fatalf("expected actual adjacent owner failure, got %v", err)
	}
	if got := read(t, filepath.Join(target, "guide.txt")); got != "overlay\n" {
		t.Fatal(got)
	}
	if got := read(t, filepath.Join(target, "SKILL.md")); !strings.Contains(got, "source body") {
		t.Fatal(got)
	}
	completed, err := (state.State{StateRoot: os.Getenv("AIOS_PROJECT_STATE_DIR")}).ReadState(context.Background(), project)
	if err != nil || len(completed) != 0 {
		t.Fatalf("failed component was committed: %v %v", completed, err)
	}
}

func TestDefaultUpdateInstallsActualSkillsWithoutInjectedLifecycle(t *testing.T) {
	c, _, target := defaultSkillFixture(t)
	err := cli.Run(context.Background(), "update", []string{"--components", "skills", "--client", "codex", "--scope", "project", "--skip-self-update", "--skip-doctor"}, c)
	if err == nil || !strings.Contains(err.Error(), "canonical Rex client projection owner unavailable") {
		t.Fatalf("unexpected error %v", err)
	}
	if got := read(t, filepath.Join(target, "guide.txt")); got != "overlay\n" {
		t.Fatal(got)
	}
}

func TestDefaultUninstallRemovesOwnedSkillsAndRetainsForeignSkill(t *testing.T) {
	c, _, target := defaultSkillFixture(t)
	_ = cli.Run(context.Background(), "setup", []string{"--components", "skills", "--client", "codex", "--scope", "project"}, c)
	foreign := put(t, c.ProjectRoot, ".codex/skills/user/SKILL.md", "user content\n")
	err := cli.Run(context.Background(), "uninstall", []string{"--components", "skills", "--client", "codex", "--scope", "project", "--yes"}, c)
	if err != nil {
		t.Fatal(err)
	}
	absent(t, target)
	if got := read(t, foreign); got != "user content\n" {
		t.Fatal(got)
	}
}
