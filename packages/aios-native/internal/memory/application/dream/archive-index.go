package dream

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type archiveIndex struct {
	token any
	ids   map[string]bool
}

func archiveTokenEqual(left, right any) bool {
	a, err := text16.Marshal(left)
	if err != nil {
		return false
	}
	b, err := text16.Marshal(right)
	return err == nil && string(a) == string(b)
}

func archiveIDs(values []any, u *icu.Engine) ([]string, map[string]bool, error) {
	ids := map[string]bool{}
	ordered := []string{}
	for _, raw := range values {
		id := text16.TrimSpace(sourceText(raw))
		if id != "" && !ids[id] {
			ids[id] = true
			ordered = append(ordered, id)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return u.Compare(ordered[i], ordered[j]) < 0 })
	return ordered, ids, u.Err()
}

func readArchiveIndex(file string, u *icu.Engine) (*archiveIndex, error) {
	raw, err := files.ReadText(file)
	if err != nil {
		return nil, err
	}
	value, parseErr := text16.DecodeOrdered([]byte(raw))
	if parseErr != nil {
		return nil, nil
	}
	if _, ok := value.(*text16.Object); !ok {
		return nil, nil
	}
	if field(value, "schemaVersion") != float64(1) || field(value, "kind") != "memo.dream-archive-index" {
		return nil, nil
	}
	token, ok := field(value, "sourceToken").(*text16.Object)
	if !ok {
		return nil, nil
	}
	values, ok := field(value, "archivedEventIds").([]any)
	if !ok {
		return nil, nil
	}
	_, ids, err := archiveIDs(values, u)
	return &archiveIndex{token: token, ids: ids}, err
}

func currentArchiveIndex(ctx context.Context, s *store.Store, u *icu.Engine, file string) (*archiveIndex, any, error) {
	index, err := readArchiveIndex(file, u)
	if err != nil {
		return nil, nil, err
	}
	metadata, err := archiveSourceToken(ctx, s, u, false)
	if err != nil {
		return nil, nil, err
	}
	if index != nil && archiveTokenEqual(archiveMetadata(index.token), archiveMetadata(metadata)) {
		return index, index.token, nil
	}
	token, err := archiveSourceToken(ctx, s, u, true)
	return index, token, err
}

// ReadArchiveIndex preserves the frozen derived-cache protocol. The callback
// remains the existing recall owner of proposal/receipt visibility; this module
// neither creates governance decisions nor treats the index as authoritative.
func ReadArchiveIndex(ctx context.Context, s *store.Store, u *icu.Engine, derive func() ([]string, error)) (map[string]bool, error) {
	file := filepath.Join(s.MemoRoot, "dream", "derived", "archive-index.json")
	index, token, err := currentArchiveIndex(ctx, s, u, file)
	if err != nil {
		return nil, err
	}
	if index != nil && archiveTokenEqual(index.token, token) {
		return index.ids, nil
	}
	options := s.CanonicalLockOptions()
	options.Path, err = files.LockPath(s.MemoRoot, "dream-archive-index")
	if err != nil {
		return nil, err
	}
	var result map[string]bool
	err = s.WithRootLock(ctx, options, func() error {
		locked, current, err := currentArchiveIndex(ctx, s, u, file)
		if err != nil {
			return err
		}
		if locked != nil && archiveTokenEqual(locked.token, current) {
			result = locked.ids
			return nil
		}
		for attempt := 0; attempt < 2; attempt++ {
			before, err := archiveSourceToken(ctx, s, u, true)
			if err != nil {
				return err
			}
			derived, err := derive()
			if err != nil {
				return err
			}
			values := make([]any, 0, len(derived))
			for _, id := range derived {
				values = append(values, id)
			}
			ordered, ids, err := archiveIDs(values, u)
			if err != nil {
				return err
			}
			after, err := archiveSourceToken(ctx, s, u, true)
			if err != nil {
				return err
			}
			if !archiveTokenEqual(before, after) {
				continue
			}
			next := text16.Ordered(
				text16.Field{Key: "schemaVersion", Value: 1}, text16.Field{Key: "kind", Value: "memo.dream-archive-index"},
				text16.Field{Key: "builtAt", Value: store.FormatISO(time.Now())}, text16.Field{Key: "sourceToken", Value: after},
				text16.Field{Key: "archivedEventIds", Value: ordered},
			)
			raw, err := text16.MarshalIndent(next, "", "  ")
			if err != nil {
				return err
			}
			if err = files.AtomicText(file, string(raw)+"\n"); err != nil {
				return err
			}
			result = ids
			return nil
		}
		return fmt.Errorf("Dream archive source changed during index rebuild")
	})
	return result, err
}
