package initialization_test

import (
	"context"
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

func TestCanonicalMemoWorkspaceInitialization(t *testing.T) {
	cases := []struct {
		name, body     string
		exists, legacy bool
		override       string
		wantCreated    bool
		preserveUser   bool
	}{
		{"absent", "", false, false, "", true, false},
		{"invalid", "{broken", true, false, "", true, false},
		{"empty", "", true, false, "", true, false},
		{"bom", "\ufeff{}", true, false, "", true, false},
		{"existing-object", `{"user":true}`, true, false, "", false, true},
		{"existing-null", `null`, true, false, "", false, true},
		{"existing-number", `3`, true, false, "", false, true},
		{"legacy", "", false, true, "", true, false},
		{"relative-state", "", false, false, "state/own", true, false},
	}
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
			if created != c.wantCreated {
				t.Fatalf("created mismatch: got=%t want=%t", created, c.wantCreated)
			}
			actual := read(t, file)
			if c.preserveUser {
				if string(actual) != c.body {
					t.Fatalf("existing workspace meta overwritten: got=%s want=%s", actual, c.body)
				}
			} else {
				var meta map[string]any
				if err := json.Unmarshal(actual, &meta); err != nil {
					t.Fatalf("workspace meta.json is invalid JSON: %v\n%s", err, actual)
				}
				if meta["lastUpdatedAt"] != clock || meta["schemaVersion"] != float64(1) {
					t.Fatalf("expected lastUpdatedAt=%s schemaVersion=1, got %+v", clock, meta)
				}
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

func TestCanonicalMemoSkillIndexDiscovery(t *testing.T) {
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
	if count != 6 {
		t.Fatalf("expected 6 discovered skills, got %d", count)
	}
	file := filepath.Join(root, ".aios/workspace/active-skills.json")
	var index struct {
		Skills []struct {
			Name     string   `json:"name"`
			Version  string   `json:"version"`
			Keywords []string `json:"keywords"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(read(t, file), &index); err != nil {
		t.Fatal(err)
	}
	if len(index.Skills) != 6 {
		t.Fatalf("active-skills.json count mismatch: %d", len(index.Skills))
	}
	byName := map[string]struct {
		version  string
		keywords []string
	}{}
	for _, s := range index.Skills {
		byName[s.Name] = struct {
			version  string
			keywords []string
		}{version: s.Version, keywords: s.Keywords}
	}
	alpha, ok := byName["Alpha"]
	if !ok || alpha.version != "2.1.0" || len(alpha.keywords) != 3 {
		t.Fatalf("priority deduplication or trigger parsing failed for Alpha: %+v", alpha)
	}
	if _, leaked := byName["ignored"]; leaked {
		t.Fatal(".hidden-skills was not ignored")
	}
	if _, ok := byName["legacy"]; !ok {
		t.Fatal("legacy memory/skills/legacy.json missing")
	}
	if _, err = os.Stat(filepath.Join(root, ".aios/workspaces.json")); !os.IsNotExist(err) {
		t.Fatal("initializer introduced competing workspace registry")
	}
}

func TestCanonicalMemoWorkspaceMemoryCareSession(t *testing.T) {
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
			if existing {
				if string(actual) != `{"user":"keep"}` {
					t.Fatalf("existing meta.json mutated: %s", actual)
				}
			} else {
				var meta struct {
					SessionID string `json:"sessionId"`
					CreatedAt string `json:"createdAt"`
				}
				if err := json.Unmarshal(actual, &meta); err != nil {
					t.Fatal(err)
				}
				if meta.SessionID != "workspace-memory--default" {
					t.Fatalf("unexpected sessionId: %q", meta.SessionID)
				}
				if _, err := time.Parse(time.RFC3339Nano, meta.CreatedAt); err != nil {
					t.Fatalf("invalid createdAt %q: %v", meta.CreatedAt, err)
				}
			}
			for _, name := range []string{"state.json", "pinned.md", "l2-events.jsonl"} {
				_, err := os.Stat(filepath.Join(dir, name))
				if existing && !os.IsNotExist(err) {
					t.Fatalf("fast-return repaired missing %s", name)
				}
				if !existing && err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
