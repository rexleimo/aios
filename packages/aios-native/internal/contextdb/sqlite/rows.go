package sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
)

func stringFieldValue(v any) string {
	s, _ := v.(string)
	return s
}

const eventColumns = "event_id session_id seq ts ts_epoch project agent role kind text refs_json turn_json text_hash signature_hash"
const checkpointColumns = "checkpoint_id session_id seq ts ts_epoch project agent status summary next_actions_json artifacts_json verification_result retry_count failure_category elapsed_ms cost_json telemetry_json"

func (d *DB) query(ctx context.Context, query string, args ...any) ([]contextdb.Record, error) {
	rows, err := d.conn.QueryContext(ctx, query, bindArgs(args)...)
	if err != nil {
		return nil, err
	}
	return readRows(rows)
}

func (d *DB) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.conn.ExecContext(ctx, query, bindArgs(args)...)
}

func (d *DB) UpsertSession(ctx context.Context, row contextdb.Record) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ensure(ctx); err != nil {
		return err
	}
	tags, err := jsonValue(row["tags"])
	if err != nil {
		return err
	}
	_, err = d.exec(ctx, `INSERT INTO sessions (session_id, agent, project, goal, tags_json, created_at, updated_at)
 VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(session_id) DO UPDATE SET
 agent=excluded.agent, project=excluded.project, goal=excluded.goal, tags_json=excluded.tags_json, updated_at=excluded.updated_at;`,
		row["sessionId"], row["agent"], row["project"], row["goal"], tags, row["createdAt"], row["updatedAt"])
	return err
}

func (d *DB) LatestSession(ctx context.Context, agent, project string) (contextdb.Record, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ensure(ctx); err != nil {
		return nil, err
	}
	query := "SELECT * FROM sessions WHERE agent = ?"
	args := []any{agent}
	if project != "" {
		query += " AND project = ?"
		args = append(args, project)
	}
	rows, err := d.query(ctx, query+" ORDER BY updated_at DESC LIMIT 1;", args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	out := projectSession(rows[0])
	return out, nil
}

func projectSession(row contextdb.Record) contextdb.Record {
	out := project(row, strings.Fields("session_id agent project goal tags_json created_at updated_at"), strings.Fields("sessionId agent project goal tags createdAt updatedAt"))
	out["tags"] = stringArray(stringField(row, "tags_json"))
	return out
}

func (d *DB) UpsertEvent(ctx context.Context, row contextdb.Record) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ensure(ctx); err != nil {
		return err
	}
	refsJSON, err := jsonValue(row["refs"])
	if err != nil {
		return err
	}
	refs := array(row["refs"])
	flat := ""
	if len(refs) > 0 {
		flat = "|" + strings.Join(refs, "|") + "|"
	}
	turn, err := optionalJSON(row["turn"])
	if err != nil {
		return err
	}
	trustClass := trim(stringFieldValue(row["trustClass"]))
	if trustClass == "" {
		trustClass = "model_generated"
	}
	_, err = d.exec(ctx, `INSERT INTO events (`+selectColumns(eventColumns, "")+`, trust_class, refs_flat)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
 ON CONFLICT(event_id) DO UPDATE SET ts=excluded.ts, ts_epoch=excluded.ts_epoch, project=excluded.project,
 agent=excluded.agent, role=excluded.role, kind=excluded.kind, text=excluded.text, refs_json=excluded.refs_json,
 refs_flat=excluded.refs_flat, turn_json=excluded.turn_json, text_hash=excluded.text_hash, signature_hash=excluded.signature_hash,
 trust_class=excluded.trust_class;`,
		row["eventId"], row["sessionId"], row["seq"], row["ts"], row["tsEpoch"], row["project"], row["agent"], row["role"], row["kind"], row["text"], refsJSON, turn, row["textHash"], row["signatureHash"], trustClass, flat)
	if err != nil {
		return err
	}
	if _, err = d.exec(ctx, "DELETE FROM event_refs WHERE event_id = ?", row["eventId"]); err != nil {
		return err
	}
	if len(refs) > 0 {
		tx, err := d.conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, ref := range refs {
			if ref = trim(ref); ref != "" {
				if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO event_refs (event_id, ref) VALUES (?, ?)", bindArgs([]any{row["eventId"], ref})...); err != nil {
					return err
				}
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	if _, err = d.exec(ctx, "DELETE FROM events_fts WHERE event_id = ?", row["eventId"]); err != nil {
		return err
	}
	_, err = d.exec(ctx, "INSERT INTO events_fts (event_id, kind, text, refs) VALUES (?, ?, ?, ?)", row["eventId"], row["kind"], row["text"], strings.Join(refs, " "))
	return err
}

func (d *DB) UpsertCheckpoint(ctx context.Context, row contextdb.Record) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ensure(ctx); err != nil {
		return err
	}
	next, err := jsonValue(row["nextActions"])
	if err != nil {
		return err
	}
	artifacts, err := jsonValue(row["artifacts"])
	if err != nil {
		return err
	}
	telemetryJSON, err := optionalJSON(row["telemetry"])
	if err != nil {
		return err
	}
	telemetry := object(telemetryJSON)
	cost, err := optionalJSON(telemetry["cost"])
	if err != nil {
		return err
	}
	verification, _ := telemetry["verification"].(map[string]any)
	_, err = d.exec(ctx, `INSERT INTO checkpoints (`+selectColumns(checkpointColumns, "")+`)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
 ON CONFLICT(checkpoint_id) DO UPDATE SET ts=excluded.ts, ts_epoch=excluded.ts_epoch, project=excluded.project,
 agent=excluded.agent, status=excluded.status, summary=excluded.summary, next_actions_json=excluded.next_actions_json,
 artifacts_json=excluded.artifacts_json, verification_result=excluded.verification_result, retry_count=excluded.retry_count,
 failure_category=excluded.failure_category, elapsed_ms=excluded.elapsed_ms, cost_json=excluded.cost_json, telemetry_json=excluded.telemetry_json;`,
		row["checkpointId"], row["sessionId"], row["seq"], row["ts"], row["tsEpoch"], row["project"], row["agent"], row["status"], row["summary"], next, artifacts,
		verification["result"], telemetry["retryCount"], telemetry["failureCategory"], telemetry["elapsedMs"], cost, telemetryJSON)
	if err != nil {
		return err
	}
	if _, err = d.exec(ctx, "DELETE FROM checkpoints_fts WHERE checkpoint_id = ?", row["checkpointId"]); err != nil {
		return err
	}
	failure := telemetry["failureCategory"]
	if failure == nil {
		failure = ""
	}
	_, err = d.exec(ctx, `INSERT INTO checkpoints_fts (checkpoint_id, status, summary, next_actions, artifacts, failure_category) VALUES (?, ?, ?, ?, ?, ?)`,
		row["checkpointId"], row["status"], row["summary"], strings.Join(array(row["nextActions"]), " "), strings.Join(array(row["artifacts"]), " "), failure)
	return err
}

func (d *DB) EventByID(ctx context.Context, id string) (contextdb.Record, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ensure(ctx); err != nil {
		return nil, err
	}
	rows, err := d.query(ctx, "SELECT "+selectColumns(eventColumns, "")+", trust_class FROM events WHERE event_id = ?;", id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return eventRecord(rows[0]), nil
}

func (d *DB) IndexedSeqs(ctx context.Context, session string) (contextdb.IndexedSeqs, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := contextdb.IndexedSeqs{}
	if err := d.ensure(ctx); err != nil {
		return out, err
	}
	rows, err := d.query(ctx, `SELECT (SELECT COALESCE(MAX(seq), 0) FROM events WHERE session_id = ?) AS e,
 (SELECT COALESCE(MAX(seq), 0) FROM checkpoints WHERE session_id = ?) AS c;`, session, session)
	if err != nil {
		return out, err
	}
	out.EventSeq, out.CheckpointSeq = normalizedSeq(rows[0]["e"]), normalizedSeq(rows[0]["c"])
	return out, nil
}

func (d *DB) Counts(ctx context.Context) (contextdb.IndexCounts, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := contextdb.IndexCounts{}
	if err := d.ensure(ctx); err != nil {
		return out, err
	}
	err := d.conn.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM sessions), (SELECT COUNT(*) FROM events), (SELECT COUNT(*) FROM checkpoints);`).Scan(&out.Sessions, &out.Events, &out.Checkpoints)
	return out, err
}
