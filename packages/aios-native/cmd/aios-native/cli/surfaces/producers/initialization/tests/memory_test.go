package initialization_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	i "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization"
)

const clock = "2026-11-30T00:00:00.000Z"

func memory(t *testing.T, root string, env map[string]string) *i.CanonicalMemory {
	t.Helper()
	if env == nil {
		env = map[string]string{}
	}
	env["AIOS_ICU_LIBRARY_DIR"] = os.Getenv("AIOS_ICU_LIBRARY_DIR")
	when, _ := time.Parse(time.RFC3339, clock)
	m, err := i.NewCanonicalMemory(root, env, func() time.Time { return when })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	})
	return m
}
func equalOracleBytes(t *testing.T, actual []byte, reply sourceReply) {
	t.Helper()
	if reply.Error != nil {
		t.Fatalf("source error: %+v", reply.Error)
	}
	want, err := base64.StdEncoding.DecodeString(reply.RawBase64)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, want) {
		t.Fatalf("canonical/source bytes differ:\nGo=%s\nNode=%s", actual, want)
	}
}
func TestActualMemoWorkspaceInitializationAgainstOriginal(t *testing.T) {
	cases := []struct {
		name, body     string
		exists, legacy bool
		override       string
	}{{"absent", "", false, false, ""}, {"invalid", "{broken", true, false, ""}, {"empty", "", true, false, ""}, {"bom", "\ufeff{}", true, false, ""}, {"existing-object", `{"user":true}`, true, false, ""}, {"existing-null", `null`, true, false, ""}, {"existing-number", `3`, true, false, ""}, {"legacy", "", false, true, ""}, {"relative-state", "", false, false, "state/own"}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			env := map[string]string{"AIOS_PROJECT_STATE_DIR": c.override}
			m := memory(t, root, env)
			dir := filepath.Join(root, ".aios/workspace")
			if c.legacy {
				dir = filepath.Join(root, "memory/workspace")
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if c.override != "" {
				dir = filepath.Join(root, c.override, "workspace")
			}
			file := filepath.Join(dir, "meta.json")
			if c.exists {
				put(t, file, []byte(c.body))
			}
			created, err := m.InitializeWorkspace(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			actual := read(t, file)
			if c.exists {
				put(t, file, []byte(c.body))
			} else {
				if err = os.Remove(file); err != nil {
					t.Fatal(err)
				}
			}
			want := oracle(t, map[string]any{"operation": "workspace", "workspace": root, "target": file, "clock": clock, "env": env})
			equalOracleBytes(t, actual, want)
			var result struct{ Created bool }
			if err = json.Unmarshal(want.Result, &result); err != nil {
				t.Fatal(err)
			}
			if created != result.Created {
				t.Fatalf("created changed: Go=%t Node=%t", created, result.Created)
			}
			before, _ := os.Stat(file)
			if again, err := m.InitializeWorkspace(context.Background()); err != nil || again {
				t.Fatalf("idempotence: %t %v", again, err)
			}
			after, _ := os.Stat(file)
			if !before.ModTime().Equal(after.ModTime()) {
				t.Fatal("idempotent workspace rewrite")
			}
		})
	}
}
func TestActualMemoSkillIndexAgainstCompleteOriginalDiscovery(t *testing.T) {
	root := t.TempDir()
	m := memory(t, root, nil)
	fixtures := map[string]string{
		".codex/skills/first/SKILL.md":       "---\r\nname: Alpha\r\ndescription: 'Use tools. TRIGGER: one，two、three'\r\nversion: 2.1.0\r\n---\r\nbody\r\n",
		".claude/skills/duplicate/SKILL.md":  "---\nname: alpha\ndescription: lower priority must lose\n---\n",
		".claude/skills/中文/SKILL.md":         "---\nname: 中文\ndescription: Unicode skill\n---\n",
		".gemini/skills/accents/SKILL.md":    "---\nname: écho\ndescription: trigger: café, 中文\n---\n",
		".opencode/skills/plain/SKILL.md":    "No frontmatter\n",
		".agents/skills/final/SKILL.md":      "---\nname: Zulu\n---\n",
		".codex/skills/incomplete/README.md": "No skill definition\n",
		".hidden-skills/ignored/SKILL.md":    "---\nname: ignored\n---\n",
		"memory/skills/alpha.json":           `{"name":"ALPHA","trigger_keywords":["must-lose"]}`,
		"memory/skills/legacy.json":          `{"skill_name":"legacy","trigger_keywords":["old"],"platforms":{"cli":true,"mcp":false},"mcp_servers":[{"id":"memory"},{"id":"cli"},{}],"version":"3"}`,
		"memory/skills/bad.json":             "{broken",
	}
	for path, body := range fixtures {
		put(t, filepath.Join(root, path), []byte(body))
	}
	count, err := m.RebuildSkillIndex(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, ".aios/workspace/active-skills.json")
	actual := read(t, file)
	want := oracle(t, map[string]any{"operation": "index", "workspace": root, "target": file})
	equalOracleBytes(t, actual, want)
	var result struct{ Skills []json.RawMessage }
	if err = json.Unmarshal(want.Result, &result); err != nil {
		t.Fatal(err)
	}
	if count != len(result.Skills) || count != 6 {
		t.Fatalf("source discovery count changed: %d %d", count, len(result.Skills))
	}
	if _, err = os.Stat(filepath.Join(root, ".aios/workspaces.json")); !os.IsNotExist(err) {
		t.Fatal("initializer introduced competing workspace registry")
	}
}
func TestActualMemoWorkspaceMemoryAgainstOriginalCareSession(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "create", true: "existing-meta-fast-return"}[existing], func(t *testing.T) {
			root := t.TempDir()
			m := memory(t, root, nil)
			dir := filepath.Join(root, ".aios/context-db/sessions/workspace-memory--default")
			file := filepath.Join(dir, "meta.json")
			if existing {
				put(t, file, []byte(`{"user":"keep"}`))
			}
			if err := m.EnsureWorkspaceMemory(context.Background()); err != nil {
				t.Fatal(err)
			}
			actual := read(t, file)
			captured := clock
			if !existing {
				var meta struct{ CreatedAt string }
				if err := json.Unmarshal(actual, &meta); err != nil {
					t.Fatal(err)
				}
				captured = meta.CreatedAt
				if _, err := time.Parse(time.RFC3339Nano, captured); err != nil {
					t.Fatal(err)
				}
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
			}
			want := oracle(t, map[string]any{"operation": "memory", "workspace": root, "target": file, "clock": captured})
			equalOracleBytes(t, actual, want)
			for _, name := range []string{"state.json", "pinned.md", "l2-events.jsonl"} {
				_, err := os.Stat(filepath.Join(dir, name))
				if existing && !os.IsNotExist(err) {
					t.Fatalf("source fast-return repaired missing %s", name)
				}
				if !existing && err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
