package memo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const sessionPrefix = "workspace-memory--"

func exists(file string) bool { _, err := os.Stat(file); return err == nil }
func readText(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return "", nil
	}
	return text16.DecodeUTF8(raw), err
}
func writeText(file, content string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(text16.UTF8(content)), 0644)
}
func writeJSON(file string, v any) error {
	raw, err := text16.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeText(file, string(raw)+"\n")
}
func readObject(file string) (map[string]any, error) {
	raw, err := readText(file)
	if err != nil {
		return nil, err
	}
	var obj map[string]any
	if text16.Unmarshal([]byte(raw), &obj) != nil {
		return nil, nil
	}
	return obj, nil
}
func (c *command) legacyDir(space string) string {
	return filepath.Join(c.contextRoot(false), "sessions", sessionPrefix+store.SanitizeSpace(space))
}

// These are the CLI's legacy helpers, not ContextDB canonical mutations:
// no summary, SQL/JSON indices, metadata touch, event dedup or session locking.
func (c *command) ensureLegacy(space string) error {
	dir := c.legacyDir(space)
	meta := filepath.Join(dir, "meta.json")
	if exists(meta) {
		return nil
	}
	id, now := sessionPrefix+store.SanitizeSpace(space), time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	if err := writeJSON(meta, map[string]any{"schemaVersion": 1, "sessionId": id, "agent": "workspace-memory", "project": filepath.Base(c.s.WorkspaceRoot), "goal": `Workspace memory space "` + store.NormalizeSpace(space) + `"`, "tags": []string{"space:" + store.NormalizeSpace(space)}, "status": "running", "createdAt": now, "updatedAt": now}); err != nil {
		return err
	}
	state := filepath.Join(dir, "state.json")
	if !exists(state) {
		if err := writeJSON(state, map[string]any{"sessionId": id, "lastEventAt": nil, "lastEventSeq": 0, "lastCheckpointAt": nil, "lastCheckpointSeq": 0, "status": "running", "nextActions": []any{}}); err != nil {
			return err
		}
	}
	for _, name := range []string{"pinned.md", "l2-events.jsonl"} {
		file := filepath.Join(dir, name)
		if !exists(file) {
			if err := writeText(file, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *command) legacyEvents(space string) ([]map[string]any, error) {
	raw, err := readText(filepath.Join(c.legacyDir(space), "l2-events.jsonl"))
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, line := range strings.Split(raw, "\n") {
		if trim(line) == "" {
			continue
		}
		var event any
		if text16.Unmarshal([]byte(line), &event) != nil {
			continue
		}
		// JSON scalars are accepted by the old parser, then fail its memo filter.
		obj, _ := event.(map[string]any)
		rows = append(rows, obj)
	}
	return rows, nil
}
func (c *command) legacyRows(limit int) ([]store.Event, error) {
	return c.legacyRowsMatching("", limit)
}

func (c *command) legacyRowsMatching(query string, limit int) ([]store.Event, error) {
	rows, err := c.legacyEvents(c.space)
	if err != nil {
		return nil, err
	}
	needle := text16.RootLower(trim(query))
	out := []store.Event{}
	for i := len(rows) - 1; i >= 0 && len(out) < limit; i-- {
		row := rows[i]
		if row["kind"] != "memo" || (value.Truth(row["role"]) && value.String(row["role"]) != "user") {
			continue
		}
		if needle != "" && !strings.Contains(text16.RootLower(value.String(value.Or(row["text"], ""))), needle) {
			continue
		}
		out = append(out, store.Event(row))
	}
	// Source fallback intentionally ignores scope, agent, TTL and as-of filters.
	return out, nil
}

func (c *command) mirrorEvent(record store.Event, turnID string) error {
	if err := c.ensureLegacy(c.space); err != nil {
		return err
	}
	dir := c.legacyDir(c.space)
	stateFile := filepath.Join(dir, "state.json")
	raw, err := readText(stateFile)
	if err != nil {
		return err
	}
	state := map[string]any{}
	var decoded any
	valid := trim(raw) != "" && text16.Unmarshal([]byte(raw), &decoded) == nil
	if valid {
		state, _ = decoded.(map[string]any)
	}
	seq := value.Number(value.Field(state, "lastEventSeq"))
	if !value.Finite(seq) || seq < 0 {
		seq = 0
		rows, err := c.legacyEvents(c.space)
		if err != nil {
			return err
		}
		for _, row := range rows {
			n := value.Number(value.Field(row, "seq"))
			if value.Finite(n) && n > seq {
				seq = n
			}
		}
	}
	seq++
	legacy := map[string]any{"ts": record["ts"], "seq": seq, "role": "user", "kind": "memo", "text": record["text"], "refs": record["refs"], "turn": turn(turnID)}
	data, err := text16.Marshal(legacy)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "l2-events.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if valid && decoded == nil {
		return fmt.Errorf("Cannot read properties of null (reading 'lastCheckpointAt')")
	}
	nextActions, ok := state["nextActions"].([]any)
	if !ok {
		nextActions = []any{}
	}
	return writeJSON(stateFile, map[string]any{"sessionId": sessionPrefix + store.SanitizeSpace(c.space), "lastEventAt": record["ts"], "lastEventSeq": seq, "lastCheckpointAt": value.Coalesce(state["lastCheckpointAt"], nil), "lastCheckpointSeq": value.Coalesce(state["lastCheckpointSeq"], 0), "status": value.Or(state["status"], "running"), "nextActions": nextActions})
}
func (c *command) mirrorPinned(content string) error {
	if err := c.ensureLegacy(c.space); err != nil {
		return err
	}
	return writeText(filepath.Join(c.legacyDir(c.space), "pinned.md"), store.NormalizePinnedContent(content))
}
