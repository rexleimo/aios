package query

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var eventID = regexp.MustCompile(`^(.*)#(\d+)$`)

func GetEvent(ctx context.Context, s *store.Store, input R) (R, error) {
	id := stringField(input, "eventId")
	match := eventID.FindStringSubmatch(id)
	if match == nil {
		return nil, fmt.Errorf(`eventId must match "<sessionId>#<seq>"`)
	}
	seq := value.Number(match[2])
	if !value.Finite(seq) || seq <= 0 {
		return nil, fmt.Errorf("eventId sequence must be a positive integer")
	}
	if _, err := s.Ensure(ctx); err != nil {
		return nil, err
	}
	meta, err := s.GetSessionMeta(ctx, match[1])
	if err != nil {
		return nil, err
	}
	var indexed R
	if err = s.WithSidecarRead(ctx, func(index contextdb.Index) error { var e error; indexed, e = index.EventByID(ctx, id); return e }); err != nil {
		return nil, err
	}
	var event R
	if indexed != nil {
		event = value.Pick(indexed, "seq", "ts", "role", "kind", "text", "refs")
		if value.Truth(indexed["turn"]) {
			event["turn"] = indexed["turn"]
		}
	} else {
		events, e := s.ReadSessionEvents(ctx, match[1])
		if e != nil {
			return nil, e
		}
		for _, row := range events {
			if value.Numeric(row["seq"]) && value.Number(row["seq"]) == seq {
				event = row
				break
			}
		}
		if event == nil && seq <= float64(len(events)) {
			event = events[int(seq)-1]
		}
	}
	result := value.Pick(meta, "project", "agent")
	result["eventId"], result["sessionId"], result["event"] = id, match[1], event
	return result, nil
}
func Timeline(ctx context.Context, s *store.Store, input R) (R, error) {
	if _, err := s.Ensure(ctx); err != nil {
		return nil, err
	}
	limit := value.Limit(input, "limit", 50, 0)
	opts := contextdb.SearchOptions{Project: stringField(input, "project"), SessionID: stringField(input, "sessionId"), Limit: float64(limit)}
	items := []R{}
	err := s.WithSidecarRead(ctx, func(index contextdb.Index) error {
		events, e := index.SearchEvents(ctx, opts)
		if e != nil {
			return e
		}
		checkpoints, e := index.SearchCheckpoints(ctx, opts)
		if e != nil {
			return e
		}
		items = []R{}
		for _, kind := range []string{"event", "checkpoint"} {
			rows := events
			if kind == "checkpoint" {
				rows = checkpoints
			}
			for _, row := range rows {
				item := value.Pick(row, "ts", "tsEpoch", "project", "sessionId", "agent")
				item["itemType"] = kind
				item["label"] = value.String(value.Field(row, "role")) + "/" + value.String(value.Field(row, "kind"))
				item["details"] = value.Inline(row["text"]).String()
				item["refs"] = row["refs"]
				item["id"] = row["eventId"]
				if kind == "checkpoint" {
					item["label"] = "checkpoint/" + value.String(value.Field(row, "status"))
					item["details"] = value.Inline(row["summary"]).String()
					item["refs"] = row["artifacts"]
					item["id"] = row["checkpointId"]
				}
				items = append(items, item)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(items, func(i, j int) bool { return value.Number(items[i]["tsEpoch"]) > value.Number(items[j]["tsEpoch"]) })
	return R{"items": value.Take(items, limit)}, nil
}

// Recall's latest-row read is intentionally stricter than ordinary JSONL scans.
func readLast(file string) (R, error) {
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines := strings.Split(text16.DecodeUTF8(raw), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if value.TrimString(lines[i]) == "" {
			continue
		}
		var rawRow any
		err = text16.Unmarshal([]byte(lines[i]), &rawRow)
		if err != nil {
			return nil, fmt.Errorf("%s", value.JSONError([]byte(lines[i]), err))
		}
		if !value.Truth(rawRow) {
			return nil, nil
		}
		if row := value.Object(rawRow); row != nil {
			return row, nil
		}
		return R{}, nil
	}
	return nil, nil
}
