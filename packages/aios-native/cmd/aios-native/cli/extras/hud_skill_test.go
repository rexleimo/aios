package extras_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStrictFlagRejectionAcrossLifecycleAndTeamCLI(t *testing.T) {
	for _, cmd := range []string{"init", "setup", "update"} {
		t.Run(cmd+" rejects --adopt-legacy-superpowers=val", func(t *testing.T) {
			_, _, err := runCLI(cmd, "--adopt-legacy-superpowers=true")
			assertExit1(t, err, "does not take a value")
		})
		t.Run(cmd+" rejects --adopt-legacy-superpowers positional value", func(t *testing.T) {
			_, _, err := runCLI(cmd, "--adopt-legacy-superpowers", "true")
			assertExit1(t, err, "too many arguments")
		})
		t.Run(cmd+" rejects unknown flag", func(t *testing.T) {
			_, _, err := runCLI(cmd, "--definitely-unknown-flag")
			assertExit1(t, err, "unknown option")
		})
	}
	for _, cmd := range []string{"team", "orchestrate"} {
		t.Run(cmd+" rejects unknown flag", func(t *testing.T) {
			_, _, err := runCLI(cmd, "--definitely-unknown-flag")
			assertExit1(t, err, "unknown option")
		})
	}
}

func TestHUDCommandCLI(t *testing.T) {
	t.Run("hud --help", func(t *testing.T) {
		out, _, err := runCLI("hud", "--help")
		if err != nil {
			t.Fatalf("hud --help failed: %v", err)
		}
		if !strings.Contains(out, "Usage: aios hud") {
			t.Fatalf("unexpected hud help: %q", out)
		}
	})

	t.Run("hud rejects unknown flag and invalid preset", func(t *testing.T) {
		_, _, err := runCLI("hud", "--bogus-flag")
		assertExit1(t, err, "bogus-flag")
		_, _, err = runCLI("hud", "--preset", "invalid")
		assertExit1(t, err, "--preset")
	})

	t.Run("hud reads ContextDB session in TempDir", func(t *testing.T) {
		ws := t.TempDir()
		sessionDir := filepath.Join(ws, ".aios", "context-db", "sessions", "s-hud-1")
		if err := os.MkdirAll(sessionDir, 0755); err != nil {
			t.Fatalf("mkdir session: %v", err)
		}
		meta := `{"sessionId":"s-hud-1","agent":"codex-cli","goal":"Verify HUD wiring","status":"running","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"}`
		if err := os.WriteFile(filepath.Join(sessionDir, "meta.json"), []byte(meta), 0644); err != nil {
			t.Fatalf("write meta: %v", err)
		}
		t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
		t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(ws, ".aios"))

		out, _, err := runCLI("--project-root", ws, "hud", "--session", "s-hud-1", "--preset", "focused")
		if err != nil {
			t.Fatalf("hud focused failed: %v", err)
		}
		if !strings.Contains(out, "AIOS HUD (focused)") || !strings.Contains(out, "s-hud-1") {
			t.Fatalf("unexpected focused HUD output: %q", out)
		}

		outMin, _, err := runCLI("--project-root", ws, "hud", "--session", "s-hud-1", "--preset", "minimal")
		if err != nil {
			t.Fatalf("hud minimal failed: %v", err)
		}
		if !strings.Contains(outMin, "s-hud-1") {
			t.Fatalf("unexpected minimal HUD output: %q", outMin)
		}

		outJSON, _, err := runCLI("--project-root", ws, "hud", "--session", "s-hud-1", "--json")
		if err != nil {
			t.Fatalf("hud --json failed: %v", err)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(outJSON), &payload); err != nil {
			t.Fatalf("decode hud json: %v (raw=%q)", err, outJSON)
		}
		selection, _ := payload["selection"].(map[string]any)
		if selection["sessionId"] != "s-hud-1" {
			t.Fatalf("expected selection.sessionId=s-hud-1, got %v", selection)
		}
	})
}

func TestSkillCommandCLI(t *testing.T) {
	t.Run("skill --help", func(t *testing.T) {
		out, _, err := runCLI("skill", "--help")
		if err != nil {
			t.Fatalf("skill --help failed: %v", err)
		}
		if !strings.Contains(out, "Usage: aios skill") {
			t.Fatalf("unexpected skill help: %q", out)
		}
	})

	t.Run("skill rejects unknown subcommand and unknown flag", func(t *testing.T) {
		_, _, err := runCLI("skill", "bogus")
		assertExit1(t, err, "unknown skill subcommand")
		_, _, err = runCLI("skill", "list", "--not-a-flag")
		assertExit1(t, err, "not-a-flag")
	})

	t.Run("skill list install diagnose remove sync in TempDir", func(t *testing.T) {
		root := t.TempDir()
		project := t.TempDir()
		fakeHome := t.TempDir()
		t.Setenv("HOME", fakeHome)
		t.Setenv("USERPROFILE", fakeHome)
		t.Setenv("CODEX_HOME", filepath.Join(fakeHome, ".codex"))

		manifest := `{
  "schemaVersion": 1,
  "generatedRoots": { "codex": ".codex/skills" },
  "skills": [
    {
      "relativeSkillPath": "demo-skill",
      "installCatalogName": "demo-skill",
      "clients": ["codex"],
      "scopes": ["global", "project"],
      "repoTargets": ["codex"]
    }
  ]
}`
		if err := os.MkdirAll(filepath.Join(root, "config"), 0755); err != nil {
			t.Fatalf("mkdir config: %v", err)
		}
		if err := os.WriteFile(filepath.Join(root, "config", "skills-sync-manifest.json"), []byte(manifest), 0644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		skillDir := filepath.Join(root, "skill-sources", "demo-skill")
		if err := os.MkdirAll(skillDir, 0755); err != nil {
			t.Fatalf("mkdir skill source: %v", err)
		}
		if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: demo-skill\n---\n# Demo\n"), 0644); err != nil {
			t.Fatalf("write SKILL.md: %v", err)
		}

		listOut, _, err := runCLI("skill", "list", "--root", root, "--client", "codex", "--scope", "global", "--json")
		if err != nil {
			t.Fatalf("skill list failed: %v", err)
		}
		if !strings.Contains(listOut, `"name": "demo-skill"`) {
			t.Fatalf("expected demo-skill in list output: %q", listOut)
		}

		if _, _, err := runCLI("skill", "install", "--root", root, "--project-root", project, "--client", "codex", "--scope", "global"); err != nil {
			t.Fatalf("skill install failed: %v", err)
		}

		diagOut, _, err := runCLI("skill", "diagnose", "--root", root, "--project-root", project, "--client", "codex", "--scope", "global")
		if err != nil {
			t.Fatalf("skill diagnose failed: %v", err)
		}
		if !strings.Contains(diagOut, "[ok] codex: demo-skill") {
			t.Fatalf("unexpected diagnose output: %q", diagOut)
		}

		rmOut, _, err := runCLI("skill", "remove", "--root", root, "--project-root", project, "--client", "codex", "--scope", "global")
		if err != nil {
			t.Fatalf("skill remove failed: %v", err)
		}
		if !strings.Contains(rmOut, "[remove] codex managed skill removed") {
			t.Fatalf("unexpected remove output: %q", rmOut)
		}

		syncOut, _, err := runCLI("skill", "sync", "--root", root, "--dry-run", "--json")
		if err != nil {
			t.Fatalf("skill sync --dry-run failed: %v", err)
		}
		if !strings.Contains(syncOut, `"dryRun":true`) {
			t.Fatalf("unexpected sync dry-run output: %q", syncOut)
		}
	})
}
