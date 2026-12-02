// Package artifacts persists Learning-owned Evolution records through the
// injected canonical Memo Store. Evaluation and transition policy stay outside.
package artifacts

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
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

// PrepareVerdict binds Learning's ValidateVerdict then EvaluateVerdict. It is a
// domain operation, not a module resolver; Memo never implements their policy.
type PrepareVerdict func(any) (any, error)

type Evolution struct {
	canonical *store.Store
	prepare   PrepareVerdict
}

func New(canonical *store.Store, prepare PrepareVerdict) (*Evolution, error) {
	if canonical == nil {
		return nil, fmt.Errorf("canonical Memo Store is required")
	}
	return &Evolution{canonical: canonical, prepare: prepare}, nil
}

func (s *Evolution) root(parts ...string) string {
	return filepath.Join(append([]string{s.canonical.MemoRoot, "evolution"}, parts...)...)
}

func readJSON(ctx context.Context, file string, missing any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := files.ReadRequired(file)
	if errors.Is(err, os.ErrNotExist) {
		return missing, nil
	}
	if err != nil {
		return nil, err
	}
	return parseJSON(raw)
}

func parseJSON(raw string) (any, error) {
	var out any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func writeJSON(ctx context.Context, file string, value any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return files.AtomicText(file, string(raw)+"\n")
}

func property(value any, key string) (any, error) {
	if value == nil {
		return nil, fmt.Errorf("cannot read property %q of nil", key)
	}
	m, ok := value.(map[string]any)
	if !ok {
		return nil, nil
	}
	return m[key], nil
}

func stringField(value any) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	return fmt.Sprint(value)
}

func (s *Evolution) list(ctx context.Context, folder, orderKey string) ([]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.root(folder))
	if errors.Is(err, os.ErrNotExist) {
		return []any{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows := []any{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := files.ReadRequired(s.root(folder, entry.Name()))
		if errors.Is(err, os.ErrNotExist) {
			return []any{}, nil
		}
		if err != nil {
			return nil, err
		}
		value, err := parseJSON(raw)
		if err != nil {
			return nil, err
		}
		rows = append(rows, value)
	}
	if len(rows) < 2 {
		return rows, nil
	}
	u, err := icu.NewWithDirectory(s.canonical.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer u.Close()
	var compareError error
	sort.SliceStable(rows, func(a, b int) bool {
		if compareError != nil {
			return false
		}
		right, e := property(rows[b], orderKey)
		if e == nil {
			var left any
			left, e = property(rows[a], orderKey)
			if e == nil {
				return u.Compare(stringField(right), stringField(left)) < 0
			}
		}
		compareError = e
		return false
	})
	if compareError != nil {
		return nil, compareError
	}
	return rows, u.Err()
}
