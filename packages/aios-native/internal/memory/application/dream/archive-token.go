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
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func archiveFileToken(file string, includeContent bool) (*text16.Object, error) {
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
	return text16.Ordered(
		text16.Field{Key: "exists", Value: metadata.Exists}, text16.Field{Key: "size", Value: metadata.Size},
		text16.Field{Key: "mtimeMs", Value: metadata.ModifiedMs}, text16.Field{Key: "ctimeMs", Value: metadata.ChangedMs},
		text16.Field{Key: "contentDigest", Value: digest},
	), nil
}

func archiveFileTokenMissing() *text16.Object {
	return text16.Ordered(
		text16.Field{Key: "exists", Value: false}, text16.Field{Key: "size", Value: 0},
		text16.Field{Key: "mtimeMs", Value: 0}, text16.Field{Key: "ctimeMs", Value: 0},
		text16.Field{Key: "contentDigest", Value: files.HashParts(nil)},
	)
}

func archiveProposalsToken(ctx context.Context, s *store.Store, u *icu.Engine, includeContent bool) (*text16.Object, error) {
	root := filepath.Join(s.MemoRoot, "dream", "proposals")
	info, err := os.Stat(root)
	if os.IsNotExist(err) {
		return archiveProposalsMissing(), nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return text16.Ordered(
			text16.Field{Key: "exists", Value: true}, text16.Field{Key: "fileCount", Value: 0},
			text16.Field{Key: "contentDigest", Value: ""}, text16.Field{Key: "invalidType", Value: true},
		), nil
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
		metadata = append(metadata, text16.Ordered(
			text16.Field{Key: "relativePath", Value: relative}, text16.Field{Key: "size", Value: entry.Size},
			text16.Field{Key: "mtimeMs", Value: entry.ModifiedMs}, text16.Field{Key: "ctimeMs", Value: entry.ChangedMs},
		))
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
	return text16.Ordered(
		text16.Field{Key: "exists", Value: true}, text16.Field{Key: "fileCount", Value: len(paths)},
		text16.Field{Key: "files", Value: metadata}, text16.Field{Key: "contentDigest", Value: digest},
	), nil
}

func archiveProposalsMissing() *text16.Object {
	return text16.Ordered(
		text16.Field{Key: "exists", Value: false}, text16.Field{Key: "fileCount", Value: 0},
		text16.Field{Key: "files", Value: []any{}}, text16.Field{Key: "contentDigest", Value: files.HashParts(nil)},
	)
}

func archiveSourceToken(ctx context.Context, s *store.Store, u *icu.Engine, includeContent bool) (*text16.Object, error) {
	governance, err := archiveFileToken(filepath.Join(s.MemoRoot, "dream", "governance", "events.jsonl"), includeContent)
	if err != nil {
		return nil, err
	}
	proposals, err := archiveProposalsToken(ctx, s, u, includeContent)
	if err != nil {
		return nil, err
	}
	return text16.Ordered(text16.Field{Key: "schemaVersion", Value: 2}, text16.Field{Key: "governance", Value: governance}, text16.Field{Key: "proposals", Value: proposals}), nil
}

func archiveMetadata(raw any) *text16.Object {
	project := func(value any) any {
		if !text16.JSTruthy(value) {
			return nil
		}
		out := text16.Ordered()
		if object, ok := value.(*text16.Object); ok {
			for _, entry := range object.Entries() {
				if entry.Key != "contentDigest" {
					out.Set(entry.Key, entry.Value)
				}
			}
		}
		return out
	}
	return text16.Ordered(
		text16.Field{Key: "schemaVersion", Value: field(raw, "schemaVersion")},
		text16.Field{Key: "governance", Value: project(field(raw, "governance"))},
		text16.Field{Key: "proposals", Value: project(field(raw, "proposals"))},
	)
}
