package dream

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type RestoredSnapshot struct {
	Restored    int    `json:"restored"`
	SnapshotRef string `json:"snapshotRef"`
}

// RestoreSnapshot is storage restoration only. Proposal/receipt transitions and
// review authorization remain with the caller's existing governance owner.
func RestoreSnapshot(ctx context.Context, s *store.Store, proposalID string) (RestoredSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return RestoredSnapshot{}, err
	}
	target := SnapshotPath(s, proposalID)
	raw, err := files.ReadRequired(target)
	if errors.Is(err, os.ErrNotExist) {
		return RestoredSnapshot{}, nil
	}
	if err != nil {
		return RestoredSnapshot{}, err
	}
	snapshot, err := parsedRow(raw)
	if err != nil {
		return RestoredSnapshot{}, err
	}
	records, ok := field(snapshot, "records").([]any)
	if !ok {
		return RestoredSnapshot{}, &text16.ValueError{Name: "TypeError", Message: "snapshot.records.filter is not a function"}
	}
	restored := 0
	if field(snapshot, "storage") == "file" {
		existing, err := files.ReadText(s.FileEventsPath())
		if err != nil {
			return RestoredSnapshot{}, err
		}
		ids := []any{}
		for _, line := range strings.Split(existing, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if line == "" {
				continue
			}
			row, err := parsedRow(line)
			if err != nil {
				return RestoredSnapshot{}, err
			}
			id, err := eventID(row)
			if err != nil {
				return RestoredSnapshot{}, err
			}
			ids = append(ids, id)
		}
		missing := []string{}
		for _, record := range records {
			if err = ctx.Err(); err != nil {
				return RestoredSnapshot{}, err
			}
			line := text16.JSString(field(record, "line"))
			row, err := parsedRow(line)
			if err != nil {
				return RestoredSnapshot{}, err
			}
			id, err := eventID(row)
			if err != nil {
				return RestoredSnapshot{}, err
			}
			if !hasID(ids, id) {
				missing = append(missing, line)
			}
		}
		if len(missing) > 0 {
			if err = files.AppendText(s.FileEventsPath(), strings.Join(missing, "\n")+"\n"); err != nil {
				return RestoredSnapshot{}, err
			}
		}
		restored = len(missing)
	} else {
		for _, record := range records {
			if err = ctx.Err(); err != nil {
				return RestoredSnapshot{}, err
			}
			relative := field(record, "relativePath")
			text, ok := relative.(string)
			if !ok {
				return RestoredSnapshot{}, &text16.ValueError{Name: "TypeError", Message: "record.relativePath.split is not a function"}
			}
			file := filepath.Join(s.SplitEventsRoot(), filepath.FromSlash(text))
			if !files.Exists(file) {
				if err = files.AtomicText(file, text16.JSString(field(record, "content"))); err != nil {
					return RestoredSnapshot{}, err
				}
				restored++
			}
		}
	}
	return RestoredSnapshot{restored, "file:" + target}, nil
}
