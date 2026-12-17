package skills_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

func put(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func fixture(t *testing.T) (s.Service, l.Options, string) {
	t.Helper()
	root := t.TempDir()
	install := filepath.Join(root, "source")
	project := filepath.Join(root, "project")
	home := filepath.Join(root, "home")
	manifest := `{"generatedRoots":{"codex":".codex/skills"},"skills":[{"relativeSkillPath":"example","installCatalogName":"example","repoTargets":["codex"],"clients":["codex"],"scopes":["global","project"]}]}`
	put(t, filepath.Join(install, "config/skills-sync-manifest.json"), manifest)
	put(t, filepath.Join(install, "skill-sources/example/SKILL.md"), "---\nname: example\ndescription: test\nrepoTargets: [codex]\n---\nbody\n")
	put(t, filepath.Join(install, "skill-sources/example/guide.txt"), "base\n")
	put(t, filepath.Join(install, "skill-sources/example/clients/codex/guide.txt"), "overlay\n")
	service := s.Service{Root: install, Project: project, Home: home, Homes: map[string]string{"codex": filepath.Join(home, ".codex")}}
	return service, l.Options{Client: "codex", Scope: "project", InstallMode: "copy"}, filepath.Join(project, ".codex/skills/example")
}
func TestCopyOverlayRefreshAndOwnedUninstall(t *testing.T) {
	service, o, target := fixture(t)
	ctx := context.Background()
	if err := service.Install(ctx, o); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(target, "guide.txt")); got != "overlay\n" {
		t.Fatal(got)
	}
	if got := read(t, filepath.Join(target, "SKILL.md")); strings.Contains(got, "repoTargets") {
		t.Fatal("internal frontmatter leaked")
	}
	if _, err := os.Stat(filepath.Join(target, "clients")); !os.IsNotExist(err) {
		t.Fatal("client overlays leaked")
	}
	metadata := filepath.Join(target, ".aios-skill-install.json")
	before, _ := os.Stat(metadata)
	if err := service.Install(ctx, o); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(metadata)
	if !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("idempotent install rewrote metadata")
	}
	put(t, filepath.Join(target, "user-note"), "retained\n")
	put(t, filepath.Join(service.Root, "skill-sources/example/clients/codex/guide.txt"), "updated\n")
	if err := service.Install(ctx, o); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(target, "guide.txt")); got != "updated\n" {
		t.Fatal(got)
	}
	if got := read(t, filepath.Join(target, "user-note")); got != "retained\n" {
		t.Fatal("refresh deleted unmentioned content")
	}
	if err := service.Doctor(ctx, o); err != nil {
		t.Fatal(err)
	}
	if err := service.Uninstall(ctx, o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("owned uninstall did not remove target")
	}
}
func TestUnmanagedAndIdentityMismatchedSkillsAreRetained(t *testing.T) {
	service, o, target := fixture(t)
	put(t, filepath.Join(target, "SKILL.md"), "user skill\n")
	o.Force = true
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(target, "SKILL.md")) != "user skill\n" {
		t.Fatal("overwrote unmanaged skill")
	}
	put(t, filepath.Join(target, ".aios-skill-install.json"), `{"managedBy":"aios","kind":"installed-skill","skillName":"example","relativeSkillPath":"other","client":"codex","scope":"project","catalogSource":"skill-sources/example"}`)
	if err := service.Uninstall(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(target, "SKILL.md")) != "user skill\n" {
		t.Fatal("removed mismatched ownership")
	}
}
func TestMalformedMetadataAndCatalogErrorsStayFailures(t *testing.T) {
	service, o, target := fixture(t)
	put(t, filepath.Join(target, ".aios-skill-install.json"), "{broken")
	if err := service.Install(context.Background(), o); err == nil {
		t.Fatal("malformed ownership became success")
	}
	put(t, filepath.Join(service.Root, "config/skills-sync-manifest.json"), "{broken")
	if err := service.Install(context.Background(), o); err == nil {
		t.Fatal("bad source became empty catalog success")
	}
}
func TestGlobalCopyUsesSuppliedCanonicalHome(t *testing.T) {
	service, o, _ := fixture(t)
	o.Scope = "global"
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(service.Homes["codex"], "skills/example")
	var meta map[string]any
	if err := json.Unmarshal([]byte(read(t, filepath.Join(target, ".aios-skill-install.json"))), &meta); err != nil {
		t.Fatal(err)
	}
	if meta["scope"] != "global" || meta["client"] != "codex" {
		t.Fatal(meta)
	}
}
func TestDryRunAndCancellationCannotWrite(t *testing.T) {
	service, o, target := fixture(t)
	o.DryRun = true
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("preview mutated")
	}
	o.DryRun = false
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := service.Install(ctx, o); err == nil {
		t.Fatal("cancelled installation succeeded")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("cancellation mutated")
	}
}
func TestDefaultInstallFiltersNonDefaultSkillsAndPreservesManaged(t *testing.T) {
	root := t.TempDir()
	install := filepath.Join(root, "source")
	project := filepath.Join(root, "project")
	home := filepath.Join(root, "home")
	manifest := `{"generatedRoots":{"codex":".codex/skills"},"skills":[]}`
	put(t, filepath.Join(install, "config/skills-sync-manifest.json"), manifest)
	put(t, filepath.Join(install, "skill-sources/core/SKILL.md"), "---\nname: core\ndescription: core\nclients: [codex]\nscopes: [global]\ndefaultInstall:\n  global: true\n  project: false\n---\ncore body\n")
	put(t, filepath.Join(install, "skill-sources/optin/SKILL.md"), "---\nname: optin\ndescription: optin\nclients: [codex]\nscopes: [global]\ndefaultInstall:\n  global: false\n  project: false\n---\noptin body\n")
	put(t, filepath.Join(install, "skill-sources/user-optin/SKILL.md"), "---\nname: user-optin\ndescription: user\nclients: [codex]\nscopes: [global]\ndefaultInstall:\n  global: false\n  project: false\n---\nuser body\n")

	codexHome := filepath.Join(home, ".codex")
	service := s.Service{Root: install, Project: project, Home: home, Homes: map[string]string{"codex": codexHome}}
	ctx := context.Background()

	// Seed managed opt-in skill via explicit selection and an unmanaged user-owned dir.
	if err := service.Install(ctx, l.Options{Client: "codex", Scope: "global", InstallMode: "copy", Skills: []string{"optin"}}); err != nil {
		t.Fatal(err)
	}
	managedOptin := filepath.Join(codexHome, "skills/optin")
	if _, err := os.Stat(filepath.Join(managedOptin, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	userOptin := filepath.Join(codexHome, "skills/user-optin")
	put(t, filepath.Join(userOptin, "SKILL.md"), "user custom\n")

	// Default install should install core, preserve managed optin, and keep unmanaged user-optin.
	if err := service.Install(ctx, l.Options{Client: "codex", Scope: "global", InstallMode: "copy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(codexHome, "skills/core/SKILL.md")); err != nil {
		t.Fatalf("expected core skill installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(managedOptin, "SKILL.md")); err != nil {
		t.Fatalf("expected managed non-default skill preserved, got err=%v", err)
	}
	if got := read(t, filepath.Join(userOptin, "SKILL.md")); got != "user custom\n" {
		t.Fatalf("unmanaged user skill altered: %q", got)
	}
	// Doctor on default selection should pass without complaining about non-default skills.
	if err := service.Doctor(ctx, l.Options{Client: "codex", Scope: "global"}); err != nil {
		t.Fatal(err)
	}
}
