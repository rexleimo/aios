package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

func parseStrictJSON(raw string) (any, error) {
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return nil, err
	}
	return value, nil
}

// ReadSessionArtifactsOrdered exposes the strict filesystem artifact contract:
// metadata, required checkpoints, then optional events. No index repair occurs.
func (s *Store) ReadSessionArtifactsOrdered(ctx context.Context, id string) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	paths := s.SessionPaths(id)
	metaRaw, err := files.ReadRequired(paths.Meta)
	if err != nil {
		return nil, err
	}
	meta, err := parseStrictJSON(metaRaw)
	if err != nil {
		return nil, err
	}
	lines := func(file string, optional bool) ([]any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := files.ReadRequired(file)
		if optional && errors.Is(err, os.ErrNotExist) {
			return []any{}, nil
		}
		if err != nil {
			return nil, err
		}
		rows := []any{}
		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			row, err := parseStrictJSON(line)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		}
		return rows, nil
	}
	checkpoints, err := lines(paths.Checkpoints, false)
	if err != nil {
		return nil, err
	}
	events, err := lines(paths.Events, true)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"meta":        meta,
		"checkpoints": checkpoints,
		"events":      events,
	}, nil
}

// FindLatestMetaOrdered follows learn-eval/io.mjs's filesystem scan. Individual
// read/parse failures are best effort; sorting failures propagate after scanning.
func (s *Store) FindLatestMetaOrdered(ctx context.Context) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(s.Root, "sessions"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows := []any{}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() {
			continue
		}
		raw, err := files.ReadRequired(s.SessionPaths(entry.Name()).Meta)
		if err != nil {
			continue
		}
		meta, err := parseStrictJSON(raw)
		if err == nil {
			rows = append(rows, meta)
		}
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if len(rows) == 1 {
		return rows[0], nil
	}
	u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer u.Close()
	stamp := func(row any) (string, error) {
		if row == nil {
			return "", fmt.Errorf("cannot read updatedAt from null session metadata")
		}
		m, ok := row.(map[string]any)
		if !ok {
			return "", nil
		}
		v, exists := m["updatedAt"]
		if !exists || v == nil {
			return "", nil
		}
		return stringValue(v), nil
	}
	var comparisonError error
	sort.SliceStable(rows, func(a, b int) bool {
		if comparisonError != nil {
			return false
		}
		right, err := stamp(rows[b])
		if err != nil {
			comparisonError = err
			return false
		}
		left, err := stamp(rows[a])
		if err != nil {
			comparisonError = err
			return false
		}
		return u.Compare(right, left) < 0
	})
	if comparisonError != nil {
		return nil, comparisonError
	}
	if err := u.Err(); err != nil {
		return nil, err
	}
	return rows[0], nil
}
