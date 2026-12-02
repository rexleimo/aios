package dream

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

func jsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	default:
		return true
	}
}

func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		if x == 0 {
			return "0"
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}

func jsNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case bool:
		if x {
			return 1
		}
		return 0
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
	}
	return math.NaN()
}

var unsafeProposal = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func SnapshotPath(s *store.Store, proposalID any) string {
	return filepath.Join(s.MemoRoot, "dream", "archive", unsafeProposal.ReplaceAllString(sourceText(proposalID), "-"), "snapshot.json")
}
func sourceText(raw any) string {
	if !jsTruthy(raw) {
		return ""
	}
	return jsString(raw)
}
func field(raw any, key string) any {
	return store.Fields(raw)[key]
}
func parsedRow(raw string) (any, error) {
	var row any
	if err := json.Unmarshal([]byte(raw), &row); err != nil {
		return nil, fmt.Errorf("%s", value.JSONError([]byte(raw), err))
	}
	return row, nil
}
func eventID(raw any) (any, error) {
	if raw == nil {
		return nil, fmt.Errorf("cannot read eventId of nil")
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
	if !jsTruthy(now) {
		return store.FormatISO(time.Now()), nil
	}
	if text, ok := now.(string); ok {
		if normalized := store.NormalizeISO(text); normalized != "" {
			return normalized, nil
		}
		return "", fmt.Errorf("Invalid time value")
	}
	return store.ISOTimeValue(jsNumber(now))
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
		return CreatedSnapshot{}, fmt.Errorf("proposal is required")
	}
	storage := field(field(proposal, "source"), "storage")
	if !jsTruthy(storage) {
		storage = "file"
	}
	actions := field(proposal, "actions")
	if !jsTruthy(actions) {
		actions = []any{}
	}
	rows, ok := actions.([]any)
	if !ok {
		return CreatedSnapshot{}, fmt.Errorf("proposal.actions must be an array")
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
			if strings.TrimSpace(line) == "" {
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
				records = append(records, map[string]any{"kind": "file-line", "line": line})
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
				records = append(records, map[string]any{"kind": "split-file", "relativePath": filepath.ToSlash(relative), "content": raw})
			}
		}
	}
	created, err := snapshotTime(now)
	if err != nil {
		return CreatedSnapshot{}, err
	}
	snapshot := Snapshot{1, "memo.dream-gc-snapshot", field(proposal, "proposalId"), storage, created, records}
	target := SnapshotPath(s, snapshot.ProposalID)
	pretty, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return CreatedSnapshot{}, err
	}
	if err = files.AtomicText(target, string(pretty)+"\n"); err != nil {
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
			relative := jsString(field(record, "relativePath"))
			if err = os.Remove(filepath.Join(sourceRoot, filepath.FromSlash(relative))); err != nil {
				return CreatedSnapshot{}, err
			}
		}
	}
	return CreatedSnapshot{snapshot, target}, nil
}
