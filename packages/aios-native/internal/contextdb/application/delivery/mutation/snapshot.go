package mutation

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files/stat"
)

type Snapshot struct {
	SchemaVersion  int               `json:"schemaVersion"`
	Kind           string            `json:"kind"`
	Available      bool              `json:"available"`
	Root           string            `json:"rootDir"`
	Entries        map[string]string `json:"entries"`
	Strategy       string            `json:"strategy"`
	Roots          []string          `json:"roots"`
	MaxEntries     int               `json:"maxEntries"`
	VisitedEntries int               `json:"visitedEntries"`
	Error          string            `json:"error,omitempty"`
	ReasonCode     string            `json:"reasonCode,omitempty"`
}
type Config struct{ Root, StateRoot, Library, MaxEntries string }
type snapshotError struct{ code, message string }

func (e *snapshotError) Error() string { return e.message }

var leadingInt = regexp.MustCompile(`^[+-]?[0-9]+`)
var excluded = map[string]bool{".git": true, "node_modules": true, "dist": true, "build": true, "temp": true, "coverage": true, ".venv": true}

func Capture(ctx context.Context, cfg Config, roots []string, scoped bool) (Snapshot, error) {
	root, _ := filepath.Abs(cfg.Root)
	limit, _ := strconv.Atoi(leadingInt.FindString(strings.TrimSpace(cfg.MaxEntries)))
	if limit <= 0 {
		limit = 20000
	}
	out := Snapshot{SchemaVersion: 1, Kind: "session.workspace-snapshot", Available: true, Root: root, Entries: map[string]string{}, Strategy: "full_workspace", Roots: []string{}, MaxEntries: limit}
	if scoped {
		out.Strategy = "scoped_roots"
	} else {
		roots = []string{"."}
	}
	selected := []string{}
	seen := map[string]bool{}
	for _, raw := range roots {
		candidate := raw
		if !filepath.IsAbs(candidate) {
			candidate = filepath.Join(root, candidate)
		}
		candidate, _ = filepath.Abs(candidate)
		if !contained(root, candidate) {
			out.Available = false
			out.Error = "workspace snapshot root escapes workspace: " + raw
			out.ReasonCode = "AIOS_SESSION_WORKSPACE_SNAPSHOT_ROOT"
			return out, nil
		}
		if !seen[key(candidate)] {
			seen[key(candidate)] = true
			selected = append(selected, candidate)
		}
	}
	ordered, err := Sort(selected, cfg.Library)
	if err != nil {
		return out, err
	}
	selected = []string{}
	for _, candidate := range ordered {
		nested := false
		for _, ancestor := range ordered {
			if key(ancestor) != key(candidate) && contained(ancestor, candidate) {
				nested = true
				break
			}
		}
		if !nested {
			selected = append(selected, candidate)
		}
	}
	for _, candidate := range selected {
		relative, _ := filepath.Rel(root, candidate)
		out.Roots = append(out.Roots, normalize(relative))
	}
	state, _ := filepath.Abs(cfg.StateRoot)
	prefix := ""
	if contained(root, state) {
		relative, _ := filepath.Rel(root, state)
		prefix = normalize(relative)
	}
	skip := func(relative, name string) bool {
		return excluded[name] || prefix != "" && (relative == prefix || strings.HasPrefix(relative, prefix+"/"))
	}
	consume := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if out.VisitedEntries >= limit {
			return &snapshotError{"AIOS_SESSION_WORKSPACE_SNAPSHOT_LIMIT", fmt.Sprintf("workspace snapshot exceeded %d filesystem entries", limit)}
		}
		out.VisitedEntries++
		return nil
	}
	var walk func(string) error
	add := func(file, relative string, info os.FileInfo) error {
		if !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			return nil
		}
		signature, err := stat.SnapshotSignature(file, info)
		if err != nil {
			return err
		}
		out.Entries[relative] = signature
		return nil
	}
	walk = func(directory string) error {
		if err := consume(); err != nil {
			return err
		}
		entries, err := os.ReadDir(directory)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := consume(); err != nil {
				return err
			}
			file := filepath.Join(directory, entry.Name())
			relative, _ := filepath.Rel(root, file)
			relative = normalize(relative)
			if relative == "" || skip(relative, entry.Name()) {
				continue
			}
			if entry.IsDir() {
				if err := walk(file); err != nil {
					return err
				}
				continue
			}
			if !entry.Type().IsRegular() && entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			info, err := os.Lstat(file)
			if err != nil {
				return err
			}
			if err := add(file, relative, info); err != nil {
				return err
			}
		}
		return nil
	}
	for _, candidate := range selected {
		relative, _ := filepath.Rel(root, candidate)
		relative = normalize(relative)
		if relative != "" && skip(relative, filepath.Base(candidate)) {
			continue
		}
		if key(candidate) == key(root) {
			err = walk(candidate)
		} else {
			err = consume()
			if err == nil {
				var info os.FileInfo
				info, err = os.Lstat(candidate)
				if os.IsNotExist(err) {
					err = nil
					continue
				}
				if err == nil {
					if info.IsDir() {
						err = walk(candidate)
					} else {
						err = add(candidate, relative, info)
					}
				}
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			out.Available = false
			out.Error = err.Error()
			if specific, ok := err.(*snapshotError); ok {
				out.ReasonCode = specific.code
			}
			return out, nil
		}
	}
	return out, nil
}
