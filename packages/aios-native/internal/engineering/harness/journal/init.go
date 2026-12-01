package journal

import (
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s Store) Paths() map[string]string {
	dir := s.Dir()
	return map[string]string{"dir": dir, "iterationDir": dir, "summaryPath": filepath.Join(dir, "run-summary.json"), "controlPath": filepath.Join(dir, "control.json"), "hookEventsPath": filepath.Join(dir, "hook-events.jsonl"), "objectivePath": filepath.Join(dir, "objective.md"), "operatorNotesPath": filepath.Join(dir, "operator-notes.md")}
}
func RelativePath(root, file string) string {
	absolute, err := filepath.Abs(file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	resolved, err := filepath.Abs(root)
	if err == nil && strings.HasPrefix(absolute, resolved) {
		if relative, err := filepath.Rel(resolved, absolute); err == nil {
			return filepath.ToSlash(relative)
		}
	}
	return filepath.ToSlash(absolute)
}
func (s Store) writeText(name, text string) error {
	return s.writeAtomic(name, []byte(text16.UTF8(text)))
}
func (s Store) ReadControl() (map[string]any, error) {
	if strings.TrimSpace(s.Session) == "" {
		return nil, nil
	}
	raw := ReadJSON(s.Paths()["controlPath"])
	now, _ := time.Parse(time.RFC3339Nano, s.now())
	return valueMap(SourceControl(j.Str(s.Session), raw, now))
}
func (s Store) normalizeControl(input map[string]any) (map[string]any, error) {
	raw, err := mapValue(input)
	if err != nil {
		return nil, err
	}
	now, _ := time.Parse(time.RFC3339Nano, s.now())
	return valueMap(SourceControl(j.Str(s.Session), raw, now))
}
func (s Store) WriteControl(input map[string]any) (map[string]any, error) {
	if strings.TrimSpace(s.Session) == "" {
		return nil, fmt.Errorf("solo control requires sessionId")
	}
	control, err := s.normalizeControl(input)
	if err != nil {
		return nil, err
	}
	if err := s.Write("control.json", control); err != nil {
		return nil, err
	}
	out := clone(control)
	out["controlPath"] = s.Paths()["controlPath"]
	return out, nil
}
func (s Store) Init(input map[string]any) (map[string]any, error) {
	if strings.TrimSpace(s.Session) == "" {
		return nil, fmt.Errorf("solo run journal requires sessionId")
	}
	if err := os.MkdirAll(s.Dir(), 0755); err != nil {
		return nil, err
	}
	existing, err := s.Summary()
	if err != nil {
		return nil, err
	}
	next := clone(existing)
	next["sessionId"] = s.Session
	for key, fallback := range map[string]string{"objective": "", "provider": "codex", "clientId": "codex-cli", "profile": "standard", "aiosRootDir": "", "workspaceRoot": ""} {
		next[key] = text(input, key, text(existing, key, fallback))
	}
	next["status"] = text(existing, "status", "running")
	next["stopRequested"] = existing["stopRequested"] == true
	worktree, err := mapValue(object(input["worktree"]))
	if err != nil {
		return nil, err
	}
	normalizedTree, err := valueMap(SourceWorktree(worktree))
	if err != nil {
		return nil, err
	}
	next["worktree"] = normalizedTree
	next["continuity"] = map[string]any{"markdownPath": RelativePath(s.WorkspaceRoot, filepath.Join(s.SessionDir, "continuity-summary.md")), "jsonPath": RelativePath(s.WorkspaceRoot, filepath.Join(s.SessionDir, "continuity.json"))}
	next["createdAt"] = text(existing, "createdAt", s.now())
	next["updatedAt"] = s.now()
	summary, err := s.WriteSummary(next)
	if err != nil {
		return nil, err
	}
	control, err := s.ReadControl()
	if err != nil {
		return nil, err
	}
	control["updatedAt"] = s.now()
	control, err = s.WriteControl(control)
	if err != nil {
		return nil, err
	}
	summary["summaryPath"] = s.Paths()["summaryPath"]
	objective := fmt.Sprintf("# Solo Harness Objective\n\n- Objective: %s\n- Provider: %s\n- Profile: %s\n\n", text(summary, "objective", "(empty)"), text(summary, "provider", "(unknown)"), text(summary, "profile", "(unknown)"))
	if err = s.writeText("objective.md", objective); err != nil {
		return nil, err
	}
	for _, name := range []string{"operator-notes.md", "hook-events.jsonl"} {
		if _, err = os.ReadFile(filepath.Join(s.Dir(), name)); err != nil {
			if err = s.writeText(name, ""); err != nil {
				return nil, err
			}
		}
	}
	result := map[string]any{"sessionId": s.Session, "summary": summary, "control": control}
	for key, value := range s.Paths() {
		if key != "iterationDir" {
			result[key] = value
		}
	}
	return result, nil
}
