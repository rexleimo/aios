package skills_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	s "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, name string, overlay bool) (s.Service, l.Options, string, string) {
	t.Helper()
	base := t.TempDir()
	install, project, home := filepath.Join(base, "runtime space 中文"), filepath.Join(base, "project"), filepath.Join(base, "home")
	manifest := `{"generatedRoots":{"codex":".codex/skills"},"skills":[{"relativeSkillPath":"` + name + `","installCatalogName":"` + name + `","repoTargets":["codex"],"clients":["codex"],"scopes":["global","project"]}]}`
	put(t, filepath.Join(install, "config/skills-sync-manifest.json"), manifest)
	put(t, filepath.Join(install, "skill-sources", name, "SKILL.md"), "---\nname: "+name+"\n---\ncanonical\n")
	put(t, filepath.Join(install, ".codex/skills", name, "SKILL.md"), "generated\n")
	if overlay {
		put(t, filepath.Join(install, "skill-sources", name, "clients/codex/SKILL.md"), "overlay\n")
	}
	service := s.Service{Root: install, Project: project, Home: home, Homes: map[string]string{"codex": filepath.Join(home, ".codex")}}
	return service, l.Options{Client: "codex", Scope: "project", InstallMode: "link"}, filepath.Join(project, ".codex/skills", name), filepath.Join(install, "skill-sources", name)
}

func TestProjectScopeGuardMatchesOriginalSource(t *testing.T) {
	for _, mode := range []string{"runtime-root", "source-checkout", "package-only", "script-only", "other-package", "malformed-package", "home-only"} {
		t.Run(mode, func(t *testing.T) {
			service, o, _, _ := fixture(t, "example", false)
			o.InstallMode = "copy"
			switch mode {
			case "runtime-root":
				service.Project = service.Root
			case "source-checkout":
				put(t, filepath.Join(service.Project, "package.json"), `{"name":"aios-scripts"}`)
				put(t, filepath.Join(service.Project, "scripts/sync-skills.mjs"), "// owned\n")
			case "package-only":
				put(t, filepath.Join(service.Project, "package.json"), `{"name":"aios-scripts"}`)
			case "script-only":
				put(t, filepath.Join(service.Project, "scripts/sync-skills.mjs"), "// user\n")
			case "other-package":
				put(t, filepath.Join(service.Project, "package.json"), `{"name":"user"}`)
				put(t, filepath.Join(service.Project, "scripts/sync-skills.mjs"), "// user\n")
			case "malformed-package":
				put(t, filepath.Join(service.Project, "package.json"), "{broken")
			case "home-only":
				service.Project = service.Home
			}
			var wantMessage string
			switch mode {
			case "runtime-root":
				wantMessage = fmt.Sprintf("[err] project scope resolved to the AIOS runtime root (%s); run from your project directory or pass --project-root <path>; to install AIOS's own skills here use: node %s", service.Root, filepath.Join(service.Root, "scripts/sync-skills.mjs"))
			case "source-checkout":
				wantMessage = fmt.Sprintf("[err] %s is an AIOS source checkout; its skills are owned by sync-skills: run: node scripts/sync-skills.mjs", service.Project)
			}
			err := service.Install(context.Background(), o)
			if wantMessage != "" {
				var refused *s.ProjectScopeRefusal
				if !errors.As(err, &refused) || !refused.Refusal() || refused.Name() != "ProjectScopeRefusal" || err.Error() != wantMessage {
					t.Fatalf("project scope refusal changed: want=%q got=%v", wantMessage, err)
				}
			} else if err != nil {
				t.Fatal("ordinary project rejected", err)
			}
		})
	}
}
