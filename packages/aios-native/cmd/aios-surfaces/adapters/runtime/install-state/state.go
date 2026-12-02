package lifecycle

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type State struct {
	StateRoot string
	Now       func() time.Time
}

func (s State) file(project string) string {
	if strings.TrimSpace(s.StateRoot) != "" {
		root := strings.TrimSpace(s.StateRoot)
		if root == "~" || strings.HasPrefix(root, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				root = filepath.Join(home, strings.TrimPrefix(root, "~"))
			}
		}
		if !filepath.IsAbs(root) {
			root = filepath.Join(project, root)
		}
		return filepath.Join(root, "install-state.json")
	}
	return filepath.Join(project, ".aios", "install-state.json")
}
func (s State) ReadState(ctx context.Context, project string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(s.file(project))
	if err != nil {
		return []string{}, nil
	}
	// The source intentionally tolerates corrupt/unreadable progress as empty.
	var payload struct {
		Completed []string `json:"completed"`
	}
	if json.Unmarshal(raw, &payload) != nil || payload.Completed == nil {
		return []string{}, nil
	}
	return payload.Completed, nil
}
func (s State) WriteState(ctx context.Context, project string, completed []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	sorted := append([]string{}, completed...)
	sort.Strings(sorted)
	payload := struct {
		SchemaVersion int      `json:"schemaVersion"`
		Kind          string   `json:"kind"`
		UpdatedAt     string   `json:"updatedAt"`
		Completed     []string `json:"completed"`
	}{1, "aios.install-state.v1", now.UTC().Format("2006-01-02T15:04:05.000Z"), sorted}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	file := s.file(project)
	if err = os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(file), ".install-state-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if _, err = temp.Write(raw); err != nil {
		temp.Close()
		return err
	}
	if err = temp.Close(); err != nil {
		return err
	}
	return os.Rename(name, file)
}
