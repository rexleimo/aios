package skills_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	s "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills"
)

func TestWindowsRenamedInstallArchivesOnlyProvenOwnedPaths(t *testing.T) {
	for _, mode := range []string{"owned-copy", "owned-junction", "broken-owned-junction", "unmanaged-copy", "unrelated-junction", "blocked-new"} {
		t.Run(mode, func(t *testing.T) {
			service, o, target, _ := fixture(t, "aios-harness", false)
			oldName := "aios-long-running-harness"
			legacy := filepath.Join(filepath.Dir(target), oldName)
			oldSource := filepath.Join(service.Root, "skill-sources", oldName)
			switch mode {
			case "owned-copy", "blocked-new":
				put(t, filepath.Join(legacy, "SKILL.md"), "legacy body\n")
				raw, _ := json.Marshal(map[string]any{"managedBy": "aios", "kind": "installed-skill", "skillName": oldName, "relativeSkillPath": oldName, "client": "codex", "scope": "project", "catalogSource": "skill-sources/" + oldName})
				put(t, filepath.Join(legacy, ".aios-skill-install.json"), string(raw))
			case "owned-junction":
				put(t, filepath.Join(oldSource, "SKILL.md"), "source retained\n")
				source(t, map[string]any{"operation": "junction", "source": oldSource, "target": legacy})
			case "broken-owned-junction":
				source(t, map[string]any{"operation": "junction", "source": oldSource, "target": legacy})
			case "unmanaged-copy":
				put(t, filepath.Join(legacy, "SKILL.md"), "user\n")
			case "unrelated-junction":
				oldSource = filepath.Join(t.TempDir(), "user")
				put(t, filepath.Join(oldSource, "SKILL.md"), "user\n")
				source(t, map[string]any{"operation": "junction", "source": oldSource, "target": legacy})
			}
			if mode == "blocked-new" {
				put(t, filepath.Join(target, "SKILL.md"), "user blocks replacement\n")
			}
			if err := service.Install(context.Background(), o); err != nil {
				t.Fatal(err)
			}
			archive := filepath.Join(filepath.Dir(filepath.Dir(target)), ".aios-retired-skills")
			items, err := os.ReadDir(archive)
			owned := mode == "owned-copy" || mode == "owned-junction" || mode == "broken-owned-junction"
			if !owned {
				if !os.IsNotExist(err) {
					t.Fatal("unmanaged or blocked install archived", items, err)
				}
				if _, err := os.Lstat(legacy); err != nil {
					t.Fatal("legacy path lost", err)
				}
				return
			}
			if err != nil || len(items) != 1 {
				t.Fatal("owned legacy archive missing", items, err)
			}
			if _, err = os.Lstat(legacy); !os.IsNotExist(err) {
				t.Fatal("legacy discovery path remained", err)
			}
			archived := filepath.Join(archive, items[0].Name())
			if mode == "owned-copy" {
				if got, err := os.ReadFile(filepath.Join(archived, "SKILL.md")); err != nil || string(got) != "legacy body\n" {
					t.Fatal("legacy bytes changed", err)
				}
			} else {
				assertJunction(t, archived)
				destination, err := os.Readlink(archived)
				if err != nil || destination != oldSource {
					t.Fatal("archived link destination changed", destination, err)
				}
				if mode == "owned-junction" {
					if got, err := os.ReadFile(filepath.Join(oldSource, "SKILL.md")); err != nil || string(got) != "source retained\n" {
						t.Fatal("migration modified source", err)
					}
				}
			}
		})
	}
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
			want := source(t, map[string]any{"operation": "safety", "root": service.Root, "project": service.Project, "scope": "project", "allowError": true})
			err := service.Install(context.Background(), o)
			if sourceError, ok := want["error"].(map[string]any); ok {
				var refused *s.ProjectScopeRefusal
				if !errors.As(err, &refused) || !refused.Refusal() || refused.Name() != sourceError["name"] || err.Error() != sourceError["message"] {
					t.Fatalf("source refusal changed: want=%+v got=%v", sourceError, err)
				}
			} else if err != nil {
				t.Fatal("ordinary project rejected", err)
			}
		})
	}
}
func TestWindowsOwnedCopyLinkForceTransitionsKeepCanonicalSource(t *testing.T) {
	service, o, target, canonical := fixture(t, "example", false)
	o.InstallMode = "copy"
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	o.InstallMode = "link"
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Readlink(target); err == nil {
		t.Fatal("non-force converted managed copy")
	}
	o.Force = true
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	assertJunction(t, target)
	o.InstallMode = "copy"
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Readlink(target); err == nil {
		t.Fatal("force copy retained junction")
	}
	if _, err := os.Stat(filepath.Join(canonical, "SKILL.md")); err != nil {
		t.Fatal("force transition removed source", err)
	}
}
