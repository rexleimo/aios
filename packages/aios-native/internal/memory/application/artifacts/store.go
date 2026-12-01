// Package artifacts persists Learning-owned Evolution records through the
// injected canonical Memo Store. Evaluation and transition policy stay outside.
package artifacts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	queryvalue "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// PrepareVerdict binds Learning's ValidateVerdict then EvaluateVerdict. It is a
// domain operation, not a module resolver; Memo never implements their policy.
type PrepareVerdict func(j.Value) (j.Value, error)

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

func readJSON(ctx context.Context, file string, missing j.Value) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	raw, err := files.ReadRequired(file)
	if errors.Is(err, os.ErrNotExist) {
		return missing, nil
	}
	if err != nil {
		return j.Value{}, err
	}
	return parseJSON(raw)
}

func parseJSON(raw string) (j.Value, error) {
	if _, err := text16.DecodeOrdered([]byte(raw)); err != nil {
		return j.Value{}, &text16.ValueError{Name: "SyntaxError", Message: queryvalue.JSONError([]byte(raw), err)}
	}
	return j.Parse([]byte(raw))
}

func writeJSON(ctx context.Context, file string, value j.Value) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if value.Kind == j.Undefined {
		return files.AtomicText(file, "undefined\n")
	}
	raw, err := j.Stringify(value, 2)
	if err != nil {
		return err
	}
	return files.AtomicText(file, string(raw)+"\n")
}

func property(value j.Value, key string) (j.Value, error) {
	if value.Nullish() {
		return j.Value{}, &text16.ValueError{Name: "TypeError", Message: "Cannot read properties of " + value.JSString() + " (reading '" + key + "')"}
	}
	return value.Get(key), nil
}

// list retains source read/parse order before sorting. A malformed later file
// must fail even when an earlier null would fail in the sort comparator.
func (s *Evolution) list(ctx context.Context, folder, orderKey string) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	entries, err := os.ReadDir(s.root(folder))
	if errors.Is(err, os.ErrNotExist) {
		return j.Arr(), nil
	}
	if err != nil {
		return j.Value{}, err
	}
	rows := []j.Value{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if err := ctx.Err(); err != nil {
			return j.Value{}, err
		}
		raw, err := files.ReadRequired(s.root(folder, entry.Name()))
		if errors.Is(err, os.ErrNotExist) {
			return j.Arr(), nil
		}
		if err != nil {
			return j.Value{}, err
		}
		value, err := parseJSON(raw)
		if err != nil {
			return j.Value{}, err
		}
		rows = append(rows, value)
	}
	if len(rows) < 2 {
		return j.Arr(rows...), nil
	}
	u, err := icu.NewWithDirectory(s.canonical.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return j.Value{}, err
	}
	defer u.Close()
	var compareError error
	sort.SliceStable(rows, func(a, b int) bool {
		if compareError != nil {
			return false
		}
		// Array.sort calls compare(newer entry, earlier entry); source reads
		// its b timestamp first. Preserve that error precedence too.
		right, e := property(rows[b], orderKey)
		if e == nil {
			var left j.Value
			left, e = property(rows[a], orderKey)
			if e == nil {
				right, left = j.First(right, j.Str("")), j.First(left, j.Str(""))
				e = right.CheckCoercion()
				if e == nil {
					e = left.CheckCoercion()
				}
				if e == nil {
					return u.Compare(right.JSString(), left.JSString()) < 0
				}
			}
		}
		if _, typed := e.(*text16.ValueError); e != nil && !typed {
			e = &text16.ValueError{Name: "TypeError", Message: e.Error()}
		}
		compareError = e
		return false
	})
	if compareError != nil {
		return j.Value{}, compareError
	}
	return j.Arr(rows...), u.Err()
}
