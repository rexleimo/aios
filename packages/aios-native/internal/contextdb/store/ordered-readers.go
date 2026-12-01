package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	queryvalue "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// parseOrderedJSON retains source JSON.parse syntax diagnostics and own-property
// order. Unlike indexed readers, artifact readers do not skip malformed lines.
func parseOrderedJSON(raw string) (j.Value, error) {
	if _, err := text16.DecodeOrdered([]byte(raw)); err != nil {
		return j.Value{}, &text16.ValueError{Name: "SyntaxError", Message: queryvalue.JSONError([]byte(raw), err)}
	}
	return j.Parse([]byte(raw))
}

// ReadSessionArtifactsOrdered exposes the strict filesystem artifact contract:
// metadata, required checkpoints, then optional events. No index repair occurs.
func (s *Store) ReadSessionArtifactsOrdered(ctx context.Context, id string) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	paths := s.SessionPaths(id)
	metaRaw, err := files.ReadRequired(paths.Meta)
	if err != nil {
		return j.Value{}, err
	}
	meta, err := parseOrderedJSON(metaRaw)
	if err != nil {
		return j.Value{}, err
	}
	lines := func(file string, optional bool) (j.Value, error) {
		if err := ctx.Err(); err != nil {
			return j.Value{}, err
		}
		raw, err := files.ReadRequired(file)
		if optional && errors.Is(err, os.ErrNotExist) {
			return j.Arr(), nil
		}
		if err != nil {
			return j.Value{}, err
		}
		rows := []j.Value{}
		for _, line := range strings.Split(raw, "\n") {
			line = text16.TrimSpace(line)
			if line == "" {
				continue
			}
			row, err := parseOrderedJSON(line)
			if err != nil {
				return j.Value{}, err
			}
			rows = append(rows, row)
		}
		return j.Arr(rows...), nil
	}
	checkpoints, err := lines(paths.Checkpoints, false)
	if err != nil {
		return j.Value{}, err
	}
	events, err := lines(paths.Events, true)
	if err != nil {
		return j.Value{}, err
	}
	return j.Obj(j.Field("meta", meta), j.Field("checkpoints", checkpoints), j.Field("events", events)), nil
}

// FindLatestMetaOrdered follows learn-eval/io.mjs's filesystem scan. Individual
// read/parse failures are best effort; sorting failures propagate after scanning.
func (s *Store) FindLatestMetaOrdered(ctx context.Context) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	entries, err := os.ReadDir(filepath.Join(s.Root, "sessions"))
	if errors.Is(err, os.ErrNotExist) {
		return j.Value{Kind: j.Null}, nil
	}
	if err != nil {
		return j.Value{}, err
	}
	rows := []j.Value{}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return j.Value{}, err
		}
		if !entry.IsDir() {
			continue
		}
		raw, err := files.ReadRequired(s.SessionPaths(entry.Name()).Meta)
		if err != nil {
			continue
		}
		meta, err := parseOrderedJSON(raw)
		if err == nil {
			rows = append(rows, meta)
		}
	}
	if len(rows) == 0 {
		return j.Value{Kind: j.Null}, nil
	}
	if len(rows) == 1 {
		return rows[0], nil
	}
	u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return j.Value{}, err
	}
	defer u.Close()
	stamp := func(row j.Value) (string, error) {
		if row.Nullish() {
			return "", &text16.ValueError{Name: "TypeError", Message: "Cannot read properties of " + row.JSString() + " (reading 'updatedAt')"}
		}
		value := j.First(row.Get("updatedAt"), j.Str(""))
		if err := value.CheckCoercion(); err != nil {
			return "", &text16.ValueError{Name: "TypeError", Message: err.Error()}
		}
		return value.JSString(), nil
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
		return j.Value{}, comparisonError
	}
	if err := u.Err(); err != nil {
		return j.Value{}, err
	}
	return rows[0], nil
}
