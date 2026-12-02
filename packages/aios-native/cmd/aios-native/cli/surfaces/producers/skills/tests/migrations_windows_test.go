package skills_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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
				createJunction(t, oldSource, legacy)
			case "broken-owned-junction":
				createJunction(t, oldSource, legacy)
			case "unmanaged-copy":
				put(t, filepath.Join(legacy, "SKILL.md"), "user\n")
			case "unrelated-junction":
				oldSource = filepath.Join(t.TempDir(), "user")
				put(t, filepath.Join(oldSource, "SKILL.md"), "user\n")
				createJunction(t, oldSource, legacy)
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
