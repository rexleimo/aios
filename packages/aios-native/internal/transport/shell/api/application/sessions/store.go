// Package sessions projects existing ContextDB files for Console list/export/trash.
// It introduces no store format and never rewrites a ContextDB record.
package sessions

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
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
	if n <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) > n {
		return string(runes[:n])
	}
	return text
}

func decodeUTF8(raw []byte) string {
	return strings.ToValidUTF8(string(raw), "\uFFFD")
}

func readJSON(file string) map[string]any {
	raw, err := os.ReadFile(file)
	if err != nil {
		return map[string]any{}
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(decodeUTF8(raw)), &parsed); err != nil || parsed == nil {
		return map[string]any{}
	}
	return parsed
}

func readText(file string) string {
	raw, _ := os.ReadFile(file)
	return decodeUTF8(raw)
}

func readLines(file string) ([]any, int) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return []any{}, 0
	}
	rows := []any{}
	total := 0
	for _, line := range strings.Split(decodeUTF8(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		total++
		var value any
		if err := json.Unmarshal([]byte(line), &value); err == nil {
			rows = append(rows, value)
		}
	}
	return rows, total
}

func stringify(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		if math.Trunc(v) == v && math.Abs(v) < 1e15 {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'g', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

func nullish(value any, fallback string) string {
	if value == nil {
		return fallback
	}
	return stringify(value)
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
		goal := strings.TrimSpace(nullish(meta["goal"], ""))
		if utf8.RuneCountInString(goal) > 160 {
			goal = slice(goal, 160) + "…"
		}
		tags := []string{}
		if rawTags, ok := meta["tags"].([]any); ok {
			for _, tag := range rawTags {
				tags = append(tags, stringify(tag))
			}
		}
		_, events := readLines(filepath.Join(directory, "l2-events.jsonl"))
		_, checkpoints := readLines(filepath.Join(directory, "l1-checkpoints.jsonl"))
		rows = append(rows, map[string]any{
			"sessionId":   nullish(meta["sessionId"], entry.Name()),
			"agent":       nullish(meta["agent"], ""),
			"project":     nullish(meta["project"], ""),
			"goal":        goal,
			"status":      nullish(meta["status"], "unknown"),
			"tags":        tags,
			"createdAt":   meta["createdAt"],
			"updatedAt":   meta["updatedAt"],
			"events":      events,
			"checkpoints": checkpoints,
			"hasSummary":  strings.TrimSpace(readText(filepath.Join(directory, "l0-summary.md"))) != "",
		})
	}
	compare := s.Compare
	if compare == nil {
		compare = strings.Compare
	}
	sort.SliceStable(rows, func(a, b int) bool {
		return compare(stringify(rows[b]["updatedAt"]), stringify(rows[a]["updatedAt"])) < 0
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
	return map[string]any{
		"exportedAt":    now.UTC().Format("2006-01-02T15:04:05.000Z"),
		"schemaVersion": 1,
		"sessionId":     nullish(meta["sessionId"], id),
		"meta":          meta,
		"summary":       readText(filepath.Join(directory, "l0-summary.md")),
		"checkpoints":   checkpoints,
		"events":        events,
	}, nil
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
