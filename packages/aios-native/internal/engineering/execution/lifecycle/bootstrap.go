package lifecycle

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Tooling struct {
	Env           map[string]string
	Now           func() time.Time
	EnsureCodemap func(context.Context, turn.Options) error
}

func (t Tooling) Startup(ctx context.Context, o turn.Options) error {
	if t.EnsureCodemap != nil {
		return t.EnsureCodemap(ctx, o)
	}
	if t.Env["AIOS_CODEMAP_AUTO_INSTALL"] == "0" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(o.Workspace, ".code-review-graph", "graph.db")); err == nil {
		return nil
	}
	return fmt.Errorf("native codemap installation owner unavailable")
}
func (t Tooling) Bootstrap(ctx context.Context, o turn.Options) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	value := strings.ToLower(strings.TrimSpace(t.Env["AIOS_BOOTSTRAP_AUTO"]))
	if turn.Member(value, []string{"0", "false", "off", "no"}) {
		return "", nil
	}
	data, err := store.Open(store.Config{Workspace: o.Workspace, Env: t.Env})
	if err != nil {
		return "", err
	}
	defer data.Close()
	tasks := filepath.Join(data.StateRoot, "tasks")
	legacy := filepath.Join(o.Workspace, "tasks")
	for _, root := range []string{tasks, legacy} {
		raw, readErr := os.ReadFile(filepath.Join(root, ".current-task"))
		if readErr != nil && !os.IsNotExist(readErr) {
			return "", readErr
		}
		if text16.TrimSpace(string(raw)) != "" {
			return "", nil
		}
	}
	for _, root := range []string{tasks, legacy} {
		entries, readErr := os.ReadDir(filepath.Join(root, "pending"))
		if readErr != nil && !os.IsNotExist(readErr) {
			return "", readErr
		}
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), ".") {
				return "", nil
			}
		}
	}
	now := time.Now()
	if t.Now != nil {
		now = t.Now()
	}
	now = now.UTC()
	id := "task_" + now.Format("20060102T150405") + "_bootstrap_guidelines"
	dir := filepath.Join(tasks, "pending", id)
	row := map[string]any{"id": id, "title": "Bootstrap project guidance", "description": "Create baseline AIOS project guidance before feature work", "type": "analysis", "status": "pending", "params": map[string]any{"bootstrap": true, "project": o.Project, "agent": o.Agent, "checklist": []string{"Read AGENTS.md and repository guidelines", "Document project-specific conventions in docs/plans", "Run first scoped task with ContextDB checkpoint evidence"}}, "result": map[string]any{}, "created_at": now.Format("2006-01-02T15:04:05.000Z"), "started_at": "", "completed_at": "", "error": nil}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	raw, err := text16.MarshalIndent(row, "", "  ")
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(dir, "task.json"), append(raw, '\n'), 0644); err != nil {
		return "", err
	}
	prd := fmt.Sprintf("# Bootstrap: Establish Project Guidance\n\n## Context\n\n- Project: `%s`\n- Agent: `%s`\n- Task ID: `%s`\n- Created: `%s`\n\n## Goal\n\nCreate the minimum project guidance baseline so future AI runs do not start from an empty context.\n\n## Required Steps\n\n1. Confirm repository constraints from `AGENTS.md`.\n2. Create or update a plan artifact under `docs/plans/`.\n3. Define acceptance criteria for the next concrete engineering task.\n4. Execute the next task with ContextDB checkpoint evidence.\n\n## Definition of Done\n\n- [ ] Guidance notes are written and discoverable.\n- [ ] Next task objective is explicit and scoped.\n- [ ] At least one checkpoint includes summary + next actions.\n", o.Project, o.Agent, id, now.Format("2006-01-02"))
	if err = os.WriteFile(filepath.Join(dir, "prd.md"), []byte(prd), 0644); err != nil {
		return "", err
	}
	relative := "pending/" + id + "/task.json"
	if err = os.WriteFile(filepath.Join(tasks, ".current-task"), []byte(relative+"\n"), 0644); err != nil {
		return "", err
	}
	rootRelative, _ := filepath.Rel(o.Workspace, tasks)
	return "Bootstrap task created: " + filepath.ToSlash(rootRelative) + "/" + relative, nil
}
