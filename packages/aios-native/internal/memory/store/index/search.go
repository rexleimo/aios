package index

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

// Events loads every indexed canonical event in event_id order.
func (i *Index) Events(ctx context.Context) ([]store.Event, error) {
	rows, err := i.db.QueryContext(ctx, `SELECT event_json FROM events ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.Event{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		event := store.Event{}
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			return nil, err
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

// SearchFilter constrains FTS candidates before the LIMIT is applied so rows
// from other spaces or superseded facts cannot crowd out valid matches.
type SearchFilter struct {
	SpaceKey          string
	Scope             string
	Agent             string
	IncludeInvalid    bool
	IncludeCandidates bool
}

// SearchIDs returns IDs matched through the FTS5 + CJK bigram columns.
func (i *Index) SearchIDs(ctx context.Context, query string, limit int) ([]string, error) {
	match := buildFTSMatch(query)
	if match == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}
	rows, err := i.db.QueryContext(ctx, `SELECT event_id FROM events_fts WHERE events_fts MATCH ? ORDER BY bm25(events_fts) LIMIT ?`, match, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SearchIDsFiltered applies space, scope/principal, and supersede validity
// predicates in SQL before ordering and truncating the candidate set.
func (i *Index) SearchIDsFiltered(ctx context.Context, query string, filter SearchFilter, limit int) ([]string, error) {
	match := buildFTSMatch(query)
	if match == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}
	clauses := []string{"events_fts MATCH ?"}
	args := []any{match}
	if filter.SpaceKey != "" {
		clauses = append(clauses, "e.space_key = ?")
		args = append(args, filter.SpaceKey)
	}
	if filter.Scope != "" {
		clauses = append(clauses, "e.scope = ?")
		args = append(args, filter.Scope)
	}
	clauses = append(clauses, "(e.scope = 'project_shared' OR (e.agent <> '' AND e.agent = ?))")
	args = append(args, filter.Agent)
	if !filter.IncludeInvalid {
		clauses = append(clauses, "e.is_superseded = 0")
	}
	args = append(args, limit)
	sqlQuery := `SELECT e.event_id FROM events_fts JOIN events e ON e.event_id = events_fts.event_id WHERE ` + strings.Join(clauses, " AND ") + ` ORDER BY bm25(events_fts) LIMIT ?`
	rows, err := i.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Count returns the number of canonical events mirrored in the index.
func (i *Index) Count(ctx context.Context) (int, error) {
	var count int
	err := i.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM events`).Scan(&count)
	return count, err
}

// EventsByIDs loads selected canonical events in the caller's ID order.
func (i *Index) EventsByIDs(ctx context.Context, ids []string) ([]store.Event, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	byID := map[string]store.Event{}
	clause := strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ")
	args := make([]any, len(ids))
	for n, id := range ids {
		args[n] = id
	}
	rows, err := i.db.QueryContext(ctx, `SELECT event_id, event_json FROM events WHERE event_id IN (`+clause+`)`, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		event := store.Event{}
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			rows.Close()
			return nil, err
		}
		byID[id] = event
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	out := make([]store.Event, 0, len(byID))
	for _, id := range ids {
		if event, ok := byID[id]; ok {
			out = append(out, event)
		}
	}
	return out, nil
}

// RecordAccess increments access counters for surfaced events.
func (i *Index) RecordAccess(ctx context.Context, eventIDs []string, at time.Time) error {
	if len(eventIDs) == 0 {
		return nil
	}
	tx, err := i.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stamp := at.UTC().Format("2006-01-02T15:04:05.000Z")
	for _, id := range eventIDs {
		if id == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE events SET access_count = access_count + 1, last_accessed_at = ? WHERE event_id = ?`, stamp, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AccessStats returns persisted access counters keyed by eventId.
func (i *Index) AccessStats(ctx context.Context) (map[string]AccessStat, error) {
	rows, err := i.db.QueryContext(ctx, `SELECT event_id, access_count, last_accessed_at FROM events`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]AccessStat{}
	for rows.Next() {
		var stat AccessStat
		if err := rows.Scan(&stat.EventID, &stat.Count, &stat.LastAccess); err != nil {
			return nil, err
		}
		out[stat.EventID] = stat
	}
	return out, rows.Err()
}
