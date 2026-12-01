// Package store owns ContextDB's canonical filesystem records and cache recovery.
package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/packet/schema"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Config struct {
	Workspace    string
	Env          map[string]string
	Now          func() time.Time
	LockTimeout  time.Duration
	IndexFactory contextdb.IndexFactory
}

type Store struct {
	WorkspaceRoot, StateRoot, Root, DBPath string
	Index                                  contextdb.Index
	env                                    map[string]string
	clock                                  func() time.Time
	lockTimeout                            time.Duration
}

type Paths struct {
	Dir, Meta, Summary, Checkpoints, Events, State string
	ContinuitySummary, ContinuityJSON              string
}

func resolvePath(raw string) (string, error) {
	// GetFullPathName trims a final space on Windows; the child keeps workspace
	// resolution lexical, as Node path.resolve does, without filesystem access.
	abs, err := filepath.Abs(filepath.Join(raw, ".contextdb-path-resolution"))
	if err != nil {
		return "", err
	}
	return filepath.Dir(abs), nil
}

func Open(cfg Config) (*Store, error) {
	workspace := cfg.Workspace
	if workspace == "" {
		var err error
		workspace, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	workspace, err := resolvePath(workspace)
	if err != nil {
		return nil, err
	}
	env := map[string]string{}
	if cfg.Env == nil {
		for _, item := range os.Environ() {
			if k, v, ok := strings.Cut(item, "="); ok {
				env[k] = v
			}
		}
	} else {
		for k, v := range cfg.Env {
			env[k] = v
		}
	}
	state := trim(env["AIOS_PROJECT_STATE_DIR"])
	if state == "" {
		state = filepath.Join(workspace, ".aios")
	} else {
		if state == "~" || strings.HasPrefix(state, "~/") {
			home := env["USERPROFILE"]
			if home == "" {
				home = env["HOME"]
			}
			if home == "" {
				home, _ = os.UserHomeDir()
			}
			if state == "~" {
				state = home
			} else {
				state = filepath.Join(home, state[2:])
			}
		}
		if !filepath.IsAbs(state) {
			state = filepath.Join(workspace, state)
		}
	}
	state, err = resolvePath(state)
	if err != nil {
		return nil, err
	}
	root := filepath.Join(state, "context-db")
	legacy := filepath.Join(workspace, "memory", "context-db")
	if exists(legacy) && !exists(root) {
		root = legacy
	}
	clock := cfg.Now
	if clock == nil {
		clock = time.Now
	}
	timeout := cfg.LockTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	s := &Store{WorkspaceRoot: workspace, StateRoot: state, Root: root, DBPath: filepath.Join(root, "index", "context.db"), env: env, clock: clock, lockTimeout: timeout}
	if cfg.IndexFactory != nil {
		s.Index, err = cfg.IndexFactory(s.DBPath)
		if err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) LookupEnv(key string) string { return s.env[key] }

func (s *Store) WorkspacePath() string {
	dir := filepath.Join(s.StateRoot, "workspace")
	legacy := filepath.Join(s.WorkspaceRoot, "memory", "workspace")
	if exists(legacy) && !exists(dir) {
		return legacy
	}
	return dir
}

// WorkspaceMeta preserves the source JSON value, including null and primitives.
// Execution may project object fields after asserting the returned dynamic type.
func (s *Store) WorkspaceMeta() (any, error) {
	raw, err := readJSONBytes(filepath.Join(s.WorkspacePath(), "meta.json"))
	if err != nil {
		return nil, err
	}
	var value any
	err = text16.Unmarshal(raw, &value)
	return value, err
}

func (s *Store) InitializeWorkspace(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if _, err := s.WorkspaceMeta(); err == nil {
		return false, nil
	}
	file := filepath.Join(s.WorkspacePath(), "meta.json")
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return false, err
	}
	meta := text16.Ordered(text16.Field{Key: "schemaVersion", Value: 1}, text16.Field{Key: "workspaceVersion", Value: 1}, text16.Field{Key: "lastUpdatedAt", Value: s.iso()}, text16.Field{Key: "lastUpdatedBy", Value: ""}, text16.Field{Key: "projectName", Value: "aios"})
	return true, writeJSON(file, meta)
}

// RebuildSkillIndex persists the canonical source projection. Root precedence,
// locale sorting, deduplication and legacy task-type extraction stay together.
func (s *Store) RebuildSkillIndex(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	selected, seen := []schema.Skill{}, map[string]bool{}
	add := func(skill schema.Skill) {
		if !seen[skill.Key] {
			seen[skill.Key] = true
			selected = append(selected, skill)
		}
	}
	entries := func(dir string) ([]os.DirEntry, error) {
		rows, err := os.ReadDir(dir)
		if err != nil {
			return []os.DirEntry{}, nil
		}
		if len(rows) < 2 {
			return rows, nil
		}
		u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
		if err != nil {
			return nil, err
		}
		defer u.Close()
		sort.SliceStable(rows, func(i, j int) bool { return u.Compare(rows[i].Name(), rows[j].Name()) < 0 })
		return rows, u.Err()
	}
	for _, source := range []string{".codex/skills", ".claude/skills", ".gemini/skills", ".opencode/skills", ".agents/skills"} {
		dir := filepath.Join(s.WorkspaceRoot, source)
		rows, err := entries(dir)
		if err != nil {
			return 0, err
		}
		for _, entry := range rows {
			if err = ctx.Err(); err != nil {
				return 0, err
			}
			if !entry.IsDir() {
				continue
			}
			file := filepath.Join(dir, entry.Name(), "SKILL.md")
			raw, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			relative, _ := filepath.Rel(s.WorkspaceRoot, file)
			add(schema.MarkdownSkill(text16.DecodeUTF8(raw), entry.Name(), filepath.ToSlash(relative)))
		}
	}
	legacy := filepath.Join(s.WorkspaceRoot, "memory", "skills")
	rows, err := entries(legacy)
	if err != nil {
		return 0, err
	}
	for _, entry := range rows {
		if err = ctx.Err(); err != nil {
			return 0, err
		}
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		file := filepath.Join(legacy, entry.Name())
		raw, err := readJSONBytes(file)
		if err != nil {
			continue
		}
		value, err := text16.DecodeOrdered(raw)
		if err != nil {
			continue
		}
		relative, _ := filepath.Rel(s.WorkspaceRoot, file)
		if skill, ok := schema.LegacySkill(value, entry.Name(), filepath.ToSlash(relative)); ok {
			add(skill)
		}
	}
	if len(selected) > 1 {
		u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
		if err != nil {
			return 0, err
		}
		var comparisonError error
		sort.SliceStable(selected, func(i, j int) bool {
			first, ok := selected[i].Name.(string)
			if !ok {
				comparisonError = fmt.Errorf("a.skill.name.localeCompare is not a function")
				return false
			}
			return u.Compare(first, text16.JSString(selected[j].Name)) < 0
		})
		err = u.Err()
		u.Close()
		if comparisonError != nil {
			return 0, comparisonError
		}
		if err != nil {
			return 0, err
		}
	}
	skills := make([]any, len(selected))
	for i, skill := range selected {
		skills[i] = skill.Document
	}
	file := filepath.Join(s.WorkspacePath(), "active-skills.json")
	if err = os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return 0, err
	}
	return len(skills), writeJSON(file, text16.Ordered(text16.Field{Key: "skills", Value: skills}))
}
func (s *Store) Now() time.Time { return s.clock() }
func (s *Store) iso() string    { return s.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
func (s *Store) Close() error {
	if s.Index == nil {
		return nil
	}
	return s.Index.Close()
}
func (s *Store) requireIndex() error {
	if s.Index == nil {
		return fmt.Errorf("ContextDB requires an actual SQLite index; IndexFactory returned no index")
	}
	return nil
}

func (s *Store) SessionPaths(id string) Paths {
	dir := filepath.Join(s.Root, "sessions", id)
	return Paths{Dir: dir, Meta: filepath.Join(dir, "meta.json"), Summary: filepath.Join(dir, "l0-summary.md"), Checkpoints: filepath.Join(dir, "l1-checkpoints.jsonl"), Events: filepath.Join(dir, "l2-events.jsonl"), State: filepath.Join(dir, "state.json"), ContinuitySummary: filepath.Join(dir, "continuity-summary.md"), ContinuityJSON: filepath.Join(dir, "continuity.json")}
}
func (s *Store) indexPath(name string) string { return filepath.Join(s.Root, "index", name+".jsonl") }

func (s *Store) ensureLayout(ctx context.Context) error {
	for _, dir := range []string{"sessions", "index", "exports"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(s.Root, dir), 0755); err != nil {
			return err
		}
	}
	manifest := filepath.Join(s.Root, "manifest.json")
	if !exists(manifest) {
		if err := writeJSON(manifest, contextdb.Record{"version": 1, "layout": "l0-l1-l2", "description": "Filesystem context database for multi-CLI agent memory", "createdAt": s.iso()}); err != nil {
			return err
		}
	}
	for _, name := range []string{"sessions", "events", "checkpoints"} {
		if err := ensureFile(s.indexPath(name), ""); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) Ensure(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := s.requireIndex(); err != nil {
		return "", err
	}
	if err := s.ensureLayout(ctx); err != nil {
		return "", err
	}
	if err := s.Index.Ensure(ctx); err != nil {
		return "", err
	}
	return s.Root, nil
}
