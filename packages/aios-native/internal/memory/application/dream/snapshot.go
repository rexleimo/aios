package dream

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var unsafeProposal = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func SnapshotPath(s *store.Store, proposalID any) string {
	return filepath.Join(s.MemoRoot, "dream", "archive", unsafeProposal.ReplaceAllString(sourceText(proposalID), "-"), "snapshot.json")
}
func sourceText(raw any) string {
	if !text16.JSTruthy(raw) {
		return ""
	}
	return text16.JSString(raw)
}
func field(raw any, key string) any {
	if result, exists := store.Fields(raw)[key]; exists {
		return result
	}
	return text16.Undefined{}
}
func parsedRow(raw string) (any, error) {
	row, err := text16.DecodeOrdered([]byte(raw))
	if err != nil {
		return nil, &text16.ValueError{Name: "SyntaxError", Message: value.JSONError([]byte(raw), err)}
	}
	return row, nil
}
func eventID(raw any) (any, error) {
	if raw == nil {
		return nil, &text16.ValueError{Name: "TypeError", Message: "Cannot read properties of null (reading 'eventId')"}
	}
	return field(raw, "eventId"), nil
}
func sameID(a, b any) bool {
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return false
	}
	if a == nil {
		return b == nil
	}
	if number, ok := a.(float64); ok {
		other := b.(float64)
		return number == other || math.IsNaN(number) && math.IsNaN(other)
	}
	if reflect.TypeOf(a).Comparable() {
		return a == b
	}
	return false
}
func hasID(ids []any, id any) bool {
	for _, existing := range ids {
		if sameID(existing, id) {
			return true
		}
	}
	return false
}
func snapshotTime(now any) (string, error) {
	if !text16.JSTruthy(now) {
		return store.FormatISO(time.Now()), nil
	}
	if date, ok := now.(text16.Date); ok {
		return store.ISOTimeValue(date.Milliseconds)
	}
	if text, ok := now.(string); ok {
		if normalized := store.NormalizeISO(text); normalized != "" {
			return normalized, nil
		}
		return "", &text16.ValueError{Name: "RangeError", Message: "Invalid time value"}
	}
	return store.ISOTimeValue(text16.JSNumber(now))
}

type Snapshot struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	ProposalID    any    `json:"proposalId"`
	Storage       any    `json:"storage"`
	CreatedAt     string `json:"createdAt"`
	Records       []any  `json:"records"`
}
type CreatedSnapshot struct {
	Snapshot Snapshot `json:"snapshot"`
	Target   string   `json:"target"`
}

// CreateGCSnapshot is the existing storage seam: snapshot before rewrite/unlink.
// It grants no review authority and adds no transaction-wide lock. A governance
// caller composes it inside Store.WithRootLock, as the source caller does.
func CreateGCSnapshot(ctx context.Context, s *store.Store, proposal, now any) (CreatedSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return CreatedSnapshot{}, err
	}
	if proposal == nil {
		return CreatedSnapshot{}, &text16.ValueError{Name: "TypeError", Message: "Cannot read properties of null (reading 'source')"}
	}
	storage := field(field(proposal, "source"), "storage")
	if !text16.JSTruthy(storage) {
		storage = "file"
	}
	actions := field(proposal, "actions")
	if !text16.JSTruthy(actions) {
		actions = []any{}
	}
	rows, ok := actions.([]any)
	if !ok {
		return CreatedSnapshot{}, &text16.ValueError{Name: "TypeError", Message: "(proposal.actions || []).map is not a function"}
	}
	targets := []any{}
	for _, action := range rows {
		id, err := eventID(action)
		if err != nil {
			return CreatedSnapshot{}, err
		}
		targets = append(targets, id)
	}
	records := []any{}
	survivors := []string{}
	sourceRoot := s.SplitEventsRoot()
	if storage == "file" {
		raw, err := files.ReadText(s.FileEventsPath())
		if err != nil {
			return CreatedSnapshot{}, err
		}
		for _, line := range strings.Split(raw, "\n") {
			if err = ctx.Err(); err != nil {
				return CreatedSnapshot{}, err
			}
			line = strings.TrimSuffix(line, "\r")
			if text16.TrimSpace(line) == "" {
				continue
			}
			row, err := parsedRow(line)
			if err != nil {
				return CreatedSnapshot{}, err
			}
			id, err := eventID(row)
			if err != nil {
				return CreatedSnapshot{}, err
			}
			if hasID(targets, id) {
				records = append(records, text16.Ordered(text16.Field{Key: "kind", Value: "file-line"}, text16.Field{Key: "line", Value: line}))
			} else {
				survivors = append(survivors, line)
			}
		}
	} else {
		paths, err := files.Walk(ctx, sourceRoot, s.LookupEnv("AIOS_ICU_LIBRARY_DIR"), func(_ context.Context, file string, _ os.DirEntry) (bool, error) {
			return strings.HasSuffix(file, ".json"), nil
		})
		if err != nil {
			return CreatedSnapshot{}, err
		}
		for _, file := range paths {
			raw, err := files.ReadRequired(file)
			if err != nil {
				return CreatedSnapshot{}, err
			}
			row, err := parsedRow(raw)
			if err != nil {
				return CreatedSnapshot{}, err
			}
			id, err := eventID(row)
			if err != nil {
				return CreatedSnapshot{}, err
			}
			if hasID(targets, id) {
				relative, err := filepath.Rel(sourceRoot, file)
				if err != nil {
					return CreatedSnapshot{}, err
				}
				records = append(records, text16.Ordered(text16.Field{Key: "kind", Value: "split-file"}, text16.Field{Key: "relativePath", Value: filepath.ToSlash(relative)}, text16.Field{Key: "content", Value: raw}))
			}
		}
	}
	created, err := snapshotTime(now)
	if err != nil {
		return CreatedSnapshot{}, err
	}
	snapshot := Snapshot{1, "memo.dream-gc-snapshot", field(proposal, "proposalId"), storage, created, records}
	target := SnapshotPath(s, snapshot.ProposalID)
	raw, err := text16.Stringify(snapshot)
	if err != nil {
		return CreatedSnapshot{}, err
	}
	var pretty bytes.Buffer
	if err = json.Indent(&pretty, raw, "", "  "); err != nil {
		return CreatedSnapshot{}, err
	}
	if err = files.AtomicText(target, pretty.String()+"\n"); err != nil {
		return CreatedSnapshot{}, err
	}
	if storage == "file" {
		next := ""
		if len(survivors) > 0 {
			next = strings.Join(survivors, "\n") + "\n"
		}
		if err = files.AtomicText(s.FileEventsPath(), next); err != nil {
			return CreatedSnapshot{}, err
		}
	} else {
		for _, record := range records {
			relative := text16.JSString(field(record, "relativePath"))
			if err = os.Remove(filepath.Join(sourceRoot, filepath.FromSlash(relative))); err != nil {
				return CreatedSnapshot{}, err
			}
		}
	}
	return CreatedSnapshot{snapshot, target}, nil
}
