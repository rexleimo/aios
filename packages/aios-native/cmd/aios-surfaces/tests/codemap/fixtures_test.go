package codemap_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func prepareSkills(t *testing.T, root, mode string) {
	t.Helper()
	if !strings.HasPrefix(mode, "skills-") {
		return
	}
	install := filepath.Join(root, "install")
	if err := os.MkdirAll(filepath.Join(install, "skill-sources"), 0755); err != nil {
		t.Fatal(err)
	}
	if mode == "skills-missing-manifest" {
		return
	}
	manifest := map[string]any{"generatedRoots": map[string]string{"claude": ".claude/skills", "codex": ".codex/skills"}, "skills": []any{map[string]any{"relativeSkillPath": "sample", "repoTargets": []string{"claude", "codex"}}}}
	if mode == "skills-replaceable" {
		manifest["legacyReplaceable"] = []string{".claude/skills/sample"}
	}
	if mode == "skills-muted" {
		manifest["legacyUnmanaged"] = []string{".claude/skills/sample"}
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(install, "config", "skills-sync-manifest.json"), raw)
	source := "---\r\nname: sample\r\ndescription: Example skill\r\nrepoTargets: [claude, codex]\r\nclients: [claude]\r\n---\r\nRead sample.\r\n"
	put(t, filepath.Join(install, "skill-sources", "sample", "SKILL.md"), []byte(source))
	put(t, filepath.Join(install, "skill-sources", "sample", "README.md"), []byte("sample extra\r\n"))
	put(t, filepath.Join(install, "skill-sources", "sample", "clients", "claude", "README.md"), []byte("claude override\n"))
	if mode == "skills-install" {
		return
	}
	target := filepath.Join(install, ".claude", "skills", "sample")
	meta := func(relative, surface string) []byte {
		raw, err := json.MarshalIndent(map[string]any{"schemaVersion": 1, "managedBy": "aios", "kind": "generated-skill", "relativeSkillPath": relative, "targetSurface": surface, "targetRelativePath": relative, "source": "skill-sources/" + relative}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if mode == "skills-orphan" {
		put(t, filepath.Join(install, ".claude", "skills", "gone", ".aios-skill-sync.json"), meta("gone", "claude"))
		put(t, filepath.Join(install, ".claude", "skills", "gone", "SKILL.md"), []byte("old\n"))
		return
	}
	if mode == "skills-reused" || mode == "skills-adopt" {
		put(t, filepath.Join(target, "SKILL.md"), []byte("---\nname: sample\ndescription: Example skill\n---\nRead sample.\n"))
		put(t, filepath.Join(target, "README.md"), []byte("claude override\n"))
	} else {
		put(t, filepath.Join(target, "SKILL.md"), []byte("User kept bytes\n"))
	}
	if mode == "skills-update" || mode == "skills-reused" || mode == "skills-legacy" {
		surface := "claude"
		if mode == "skills-legacy" {
			surface = "codex"
		}
		put(t, filepath.Join(target, ".aios-skill-sync.json"), meta("sample", surface))
	}
}
