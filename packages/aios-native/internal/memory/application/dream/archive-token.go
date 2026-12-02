package dream

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files/stat"
)

func archiveFileToken(file string, includeContent bool) (map[string]any, error) {
	metadata, err := stat.Source(file)
	if err != nil {
		return nil, err
	}
	digest := files.HashParts(nil)
	if metadata.Exists {
		digest = ""
		if includeContent {
			content, readErr := files.ReadRequired(file)
			if os.IsNotExist(readErr) {
				return archiveFileTokenMissing(), nil
			}
			if readErr != nil {
				return nil, readErr
			}
			digest = files.HashParts([]files.Part{{RelativePath: filepath.Base(file), Content: content}})
		}
	}
	return map[string]any{
		"exists":        metadata.Exists,
		"size":          metadata.Size,
		"mtimeMs":       metadata.ModifiedMs,
		"ctimeMs":       metadata.ChangedMs,
		"contentDigest": digest,
	}, nil
}

func archiveFileTokenMissing() map[string]any {
	return map[string]any{
		"exists":        false,
		"size":          0,
		"mtimeMs":       0,
		"ctimeMs":       0,
		"contentDigest": files.HashParts(nil),
	}
}

func archiveProposalsToken(ctx context.Context, s *store.Store, u *icu.Engine, includeContent bool) (map[string]any, error) {
	root := filepath.Join(s.MemoRoot, "dream", "proposals")
	info, err := os.Stat(root)
	if os.IsNotExist(err) {
		return archiveProposalsMissing(), nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return map[string]any{
			"exists":        true,
			"fileCount":     0,
			"contentDigest": "",
			"invalidType":   true,
		}, nil
	}
	paths, err := files.Walk(ctx, root, s.LookupEnv("AIOS_ICU_LIBRARY_DIR"), func(_ context.Context, file string, _ os.DirEntry) (bool, error) {
		return strings.HasSuffix(file, ".json"), nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(paths, func(i, j int) bool {
		left, _ := filepath.Rel(root, paths[i])
		right, _ := filepath.Rel(root, paths[j])
		return u.Compare(filepath.ToSlash(left), filepath.ToSlash(right)) < 0
	})
	if err = u.Err(); err != nil {
		return nil, err
	}
	metadata, parts := []any{}, []files.Part{}
	for _, file := range paths {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		entry, statErr := stat.Source(file)
		if statErr != nil {
			return nil, statErr
		}
		if !entry.Exists {
			return archiveProposalsMissing(), nil
		}
		relative, _ := filepath.Rel(root, file)
		relative = filepath.ToSlash(relative)
		metadata = append(metadata, map[string]any{
			"relativePath": relative,
			"size":         entry.Size,
			"mtimeMs":      entry.ModifiedMs,
			"ctimeMs":      entry.ChangedMs,
		})
		if includeContent {
			content, readErr := files.ReadRequired(file)
			if os.IsNotExist(readErr) {
				return archiveProposalsMissing(), nil
			}
			if readErr != nil {
				return nil, readErr
			}
			parts = append(parts, files.Part{RelativePath: relative, Content: content})
		}
	}
	digest := ""
	if includeContent {
		digest = files.HashParts(parts)
	}
	return map[string]any{
		"exists":        true,
		"fileCount":     len(paths),
		"files":         metadata,
		"contentDigest": digest,
	}, nil
}

func archiveProposalsMissing() map[string]any {
	return map[string]any{
		"exists":        false,
		"fileCount":     0,
		"files":         []any{},
		"contentDigest": files.HashParts(nil),
	}
}

func archiveSourceToken(ctx context.Context, s *store.Store, u *icu.Engine, includeContent bool) (map[string]any, error) {
	governance, err := archiveFileToken(filepath.Join(s.MemoRoot, "dream", "governance", "events.jsonl"), includeContent)
	if err != nil {
		return nil, err
	}
	proposals, err := archiveProposalsToken(ctx, s, u, includeContent)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"schemaVersion": 2,
		"governance":    governance,
		"proposals":     proposals,
	}, nil
}

func archiveMetadata(raw any) map[string]any {
	project := func(value any) any {
		if !jsTruthy(value) {
			return nil
		}
		out := map[string]any{}
		if object, ok := value.(map[string]any); ok {
			for k, v := range object {
				if k != "contentDigest" {
					out[k] = v
				}
			}
		}
		return out
	}
	return map[string]any{
		"schemaVersion": field(raw, "schemaVersion"),
		"governance":    project(field(raw, "governance")),
		"proposals":     project(field(raw, "proposals")),
	}
}
