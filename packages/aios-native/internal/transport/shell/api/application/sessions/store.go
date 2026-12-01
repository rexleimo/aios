// Package sessions projects existing ContextDB files for Console list/export/trash.
// It introduces no store format and never rewrites a ContextDB record.
package sessions

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

type Store struct {
	Root, Home string
	Env        func(string) string
	Now        func() time.Time
	Compare    func(string, string) int
}

func (s Store) stateRoot() string {
	root, _ := filepath.Abs(s.Root)
	env := s.Env
	if env == nil {
		env = os.Getenv
	}
	declared := strings.TrimSpace(env("AIOS_PROJECT_STATE_DIR"))
	if declared != "" {
		if !filepath.IsAbs(declared) {
			declared = filepath.Join(root, declared)
		}
		return filepath.Clean(declared)
	}
	if _, err := os.Stat(filepath.Join(root, "bundle-manifest.json")); err == nil {
		home := env("USERPROFILE")
		if home == "" {
			home = env("HOME")
		}
		if home == "" {
			home = s.Home
		}
		if home == "" {
			home, _ = os.UserHomeDir()
		}
		return filepath.Join(home, ".aios")
	}
	return filepath.Join(root, ".aios")
}
func (s Store) directory(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", &Error{400, "invalid session id: " + slice(id, 40)}
	}
	base := filepath.Join(s.stateRoot(), "context-db/sessions")
	directory := filepath.Join(base, id)
	if !strings.HasPrefix(directory, base+string(filepath.Separator)) {
		return "", &Error{400, "session id escapes the sessions directory: " + id}
	}
	return directory, nil
}
func slice(text string, n int) string {
	units := text16.Units(text)
	if len(units) > n {
		units = units[:n]
	}
	return text16.FromUnits(units)
}
func readJSON(file string) j.Value {
	bytes, err := os.ReadFile(file)
	if err != nil {
		return j.Obj()
	}
	value, err := j.Parse([]byte(text16.DecodeUTF8(bytes)))
	if err != nil {
		return j.Obj()
	}
	return value
}
func readText(file string) string { bytes, _ := os.ReadFile(file); return text16.DecodeUTF8(bytes) }
func readLines(file string) ([]j.Value, int) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return []j.Value{}, 0
	}
	rows := []j.Value{}
	total := 0
	for _, line := range strings.Split(text16.DecodeUTF8(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		total++
		if value, err := j.Parse([]byte(line)); err == nil {
			rows = append(rows, value)
		}
	}
	return rows, total
}
func nullish(value j.Value, fallback string) string {
	if value.Nullish() {
		return fallback
	}
	return value.JSString()
}
func valueOrNull(value j.Value) any {
	if value.Kind == j.Undefined {
		return nil
	}
	return value
}
func (s Store) List() []map[string]any {
	base := filepath.Join(s.stateRoot(), "context-db/sessions")
	entries, err := os.ReadDir(base)
	if err != nil {
		return []map[string]any{}
	}
	rows := []map[string]any{}
	for _, entry := range entries {
		if !entry.IsDir() || !idPattern.MatchString(entry.Name()) {
			continue
		}
		directory := filepath.Join(base, entry.Name())
		if _, err := os.Stat(filepath.Join(directory, "meta.json")); err != nil {
			continue
		}
		meta := readJSON(filepath.Join(directory, "meta.json"))
		goal := j.Trim(nullish(meta.Get("goal"), ""))
		if len(text16.Units(goal)) > 160 {
			goal = slice(goal, 160) + "…"
		}
		tags := []string{}
		if meta.Get("tags").Kind == j.Array {
			for _, tag := range meta.Get("tags").Items {
				tags = append(tags, tag.JSString())
			}
		}
		_, events := readLines(filepath.Join(directory, "l2-events.jsonl"))
		_, checkpoints := readLines(filepath.Join(directory, "l1-checkpoints.jsonl"))
		rows = append(rows, map[string]any{"sessionId": nullish(meta.Get("sessionId"), entry.Name()), "agent": nullish(meta.Get("agent"), ""), "project": nullish(meta.Get("project"), ""), "goal": goal, "status": nullish(meta.Get("status"), "unknown"), "tags": tags, "createdAt": valueOrNull(meta.Get("createdAt")), "updatedAt": valueOrNull(meta.Get("updatedAt")), "events": events, "checkpoints": checkpoints, "hasSummary": j.Trim(readText(filepath.Join(directory, "l0-summary.md"))) != ""})
	}
	compare := s.Compare
	if compare == nil {
		compare = strings.Compare
	}
	asString := func(value any) string {
		if value == nil {
			return ""
		}
		if v, ok := value.(j.Value); ok {
			return v.JSString()
		}
		return fmt.Sprint(value)
	}
	sort.SliceStable(rows, func(a, b int) bool {
		return compare(asString(rows[b]["updatedAt"]), asString(rows[a]["updatedAt"])) < 0
	})
	return rows
}
func (s Store) Export(id string) (map[string]any, error) {
	directory, err := s.directory(id)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(directory); err != nil {
		if os.IsNotExist(err) {
			return nil, &Error{404, "no such session: " + id}
		}
		return nil, err
	}
	meta := readJSON(filepath.Join(directory, "meta.json"))
	checkpoints, _ := readLines(filepath.Join(directory, "l1-checkpoints.jsonl"))
	events, _ := readLines(filepath.Join(directory, "l2-events.jsonl"))
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	return map[string]any{"exportedAt": now.UTC().Format("2006-01-02T15:04:05.000Z"), "schemaVersion": 1, "sessionId": nullish(meta.Get("sessionId"), id), "meta": meta, "summary": readText(filepath.Join(directory, "l0-summary.md")), "checkpoints": checkpoints, "events": events}, nil
}
func (s Store) Trash(id string) (string, error) {
	directory, err := s.directory(id)
	if err != nil {
		return "", err
	}
	_, err = os.Stat(directory)
	if err != nil {
		if os.IsNotExist(err) {
			return "", &Error{404, "no such session: " + id}
		}
		return "", err
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	stamp := strings.NewReplacer(":", "-", ".", "-").Replace(now.UTC().Format("2006-01-02T15:04:05.000Z"))
	target := filepath.Join(s.stateRoot(), "context-db/sessions-trash", stamp+"-"+id)
	if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return "", err
	}
	if _, err := os.Lstat(target); err == nil {
		return "", os.ErrExist
	}
	if err = os.Rename(directory, target); err != nil {
		return "", err
	}
	relative, err := filepath.Rel(s.Root, target)
	return filepath.ToSlash(relative), err
}
