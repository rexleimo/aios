// Package sqlite implements ContextDB's rebuildable SQLite sidecar. Session
// files remain authoritative; this package only maps already normalized records.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	_ "modernc.org/sqlite"
)

type DB struct {
	mu   sync.Mutex
	path string
	conn *sql.DB
}

var _ contextdb.Index = (*DB)(nil)

// Open is lazy, matching the store construction contract. Ensure creates the
// containing directory, opens SQLite, configures the connection and migrates it.
func Open(path string) (*DB, error) { return &DB{path: path}, nil }

func (d *DB) connect(ctx context.Context) error {
	if d.conn != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(d.path), 0o755); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", d.path)
	if err != nil {
		return err
	}
	// The TS oracle keeps one synchronous connection. One pooled connection also
	// keeps connection-local PRAGMAs consistent across every operation.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	_, err = db.ExecContext(ctx, `PRAGMA journal_mode = WAL;
		PRAGMA synchronous = NORMAL; PRAGMA foreign_keys = ON;
		PRAGMA busy_timeout = 5000;`)
	if err != nil {
		db.Close()
		return err
	}
	d.conn = db
	return nil
}

func (d *DB) Ensure(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ensure(ctx)
}

func (d *DB) close() error {
	if d.conn == nil {
		return nil
	}
	err := d.conn.Close()
	d.conn = nil
	return err
}

func (d *DB) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.close()
}

// Recreate first drops only owned tables, preserving unrelated SQLite tables.
// An unreadable cache is replaced along with its WAL and shared-memory files.
func (d *DB) Recreate(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.close(); err != nil {
		return err
	}
	if _, err := os.Stat(d.path); err == nil {
		if d.connect(ctx) == nil {
			_, err = d.conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF;
				DROP TABLE IF EXISTS events_fts; DROP TABLE IF EXISTS checkpoints_fts;
				DROP TABLE IF EXISTS event_refs; DROP TABLE IF EXISTS checkpoints;
				DROP TABLE IF EXISTS events; DROP TABLE IF EXISTS sessions;
				PRAGMA foreign_keys = ON;`)
			if err == nil {
				err = d.ensure(ctx)
			}
			if err == nil {
				return nil
			}
		}
		d.close()
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(d.path + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return d.ensure(ctx)
}

const schema = `
CREATE TABLE IF NOT EXISTS sessions (
 session_id TEXT PRIMARY KEY, agent TEXT NOT NULL, project TEXT NOT NULL,
 goal TEXT NOT NULL, tags_json TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS events (
 event_id TEXT PRIMARY KEY, session_id TEXT NOT NULL, seq INTEGER NOT NULL,
 ts TEXT NOT NULL, ts_epoch INTEGER NOT NULL, project TEXT NOT NULL, agent TEXT NOT NULL,
 role TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL, refs_json TEXT NOT NULL,
 refs_flat TEXT NOT NULL, turn_json TEXT, text_hash TEXT NOT NULL, signature_hash TEXT NOT NULL,
 trust_class TEXT NOT NULL DEFAULT 'model_generated',
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')), UNIQUE(session_id, seq)
);
CREATE TABLE IF NOT EXISTS event_refs (
 event_id TEXT NOT NULL, ref TEXT NOT NULL, PRIMARY KEY (event_id, ref)
);
CREATE TABLE IF NOT EXISTS checkpoints (
 checkpoint_id TEXT PRIMARY KEY, session_id TEXT NOT NULL, seq INTEGER NOT NULL,
 ts TEXT NOT NULL, ts_epoch INTEGER NOT NULL, project TEXT NOT NULL, agent TEXT NOT NULL,
 status TEXT NOT NULL, summary TEXT NOT NULL, next_actions_json TEXT NOT NULL,
 artifacts_json TEXT NOT NULL, verification_result TEXT, retry_count INTEGER,
 failure_category TEXT, elapsed_ms INTEGER, cost_json TEXT, telemetry_json TEXT,
 created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')), UNIQUE(session_id, seq)
);
CREATE VIRTUAL TABLE IF NOT EXISTS events_fts USING fts5(event_id UNINDEXED, kind, text, refs, tokenize = 'unicode61');
CREATE VIRTUAL TABLE IF NOT EXISTS checkpoints_fts USING fts5(checkpoint_id UNINDEXED, status, summary, next_actions, artifacts, failure_category, tokenize = 'unicode61');
CREATE INDEX IF NOT EXISTS idx_sessions_agent_project_updated ON sessions (agent, project, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_project_ts ON events (project, ts_epoch DESC);
CREATE INDEX IF NOT EXISTS idx_events_session_ts ON events (session_id, ts_epoch DESC);
CREATE INDEX IF NOT EXISTS idx_events_role_kind_ts ON events (role, kind, ts_epoch DESC);
CREATE INDEX IF NOT EXISTS idx_event_refs_ref ON event_refs (ref);
CREATE INDEX IF NOT EXISTS idx_event_refs_event_id ON event_refs (event_id);
CREATE INDEX IF NOT EXISTS idx_checkpoints_project_ts ON checkpoints (project, ts_epoch DESC);
CREATE INDEX IF NOT EXISTS idx_checkpoints_session_ts ON checkpoints (session_id, ts_epoch DESC);
`

func (d *DB) ensure(ctx context.Context) error {
	if err := d.connect(ctx); err != nil {
		return err
	}
	if _, err := d.conn.ExecContext(ctx, schema); err != nil {
		return err
	}
	for _, table := range []string{"checkpoints", "events"} {
		if err := d.migrateColumns(ctx, table); err != nil {
			return err
		}
	}
	_, err := d.conn.ExecContext(ctx, `
INSERT INTO events_fts (event_id, kind, text, refs)
 SELECT e.event_id, e.kind, e.text, e.refs_flat FROM events AS e
 WHERE NOT EXISTS (SELECT 1 FROM events_fts AS f WHERE f.event_id = e.event_id);
INSERT INTO checkpoints_fts (checkpoint_id, status, summary, next_actions, artifacts, failure_category)
 SELECT c.checkpoint_id, c.status, c.summary, c.next_actions_json, c.artifacts_json, COALESCE(c.failure_category, '')
 FROM checkpoints AS c
 WHERE NOT EXISTS (SELECT 1 FROM checkpoints_fts AS f WHERE f.checkpoint_id = c.checkpoint_id);
`)
	if err != nil {
		return err
	}
	_, err = d.conn.ExecContext(ctx, `INSERT OR IGNORE INTO event_refs (event_id, ref)
 SELECT e.event_id, TRIM(j.value) FROM events AS e, json_each(e.refs_json) AS j
 WHERE json_valid(e.refs_json) AND TRIM(j.value) <> '';`)
	if err == nil {
		return nil
	}
	// JSON1 is present in the selected driver. Match the historical fallback
	// nevertheless, including malformed legacy JSON and string-only ref parsing.
	return d.backfillRefs(ctx)
}

func (d *DB) migrateColumns(ctx context.Context, table string) error {
	rows, err := d.conn.QueryContext(ctx, "PRAGMA table_info("+table+");")
	if err != nil {
		return err
	}
	columns := map[string]bool{}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		columns[name] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	migrations := [][2]string{{"turn_json", "TEXT"}, {"trust_class", "TEXT NOT NULL DEFAULT 'model_generated'"}}
	if table == "checkpoints" {
		migrations = [][2]string{{"verification_result", "TEXT"}, {"retry_count", "INTEGER"},
			{"failure_category", "TEXT"}, {"elapsed_ms", "INTEGER"}, {"cost_json", "TEXT"}, {"telemetry_json", "TEXT"}}
	}
	for _, m := range migrations {
		if !columns[m[0]] {
			if _, err := d.conn.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s;", table, m[0], m[1])); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *DB) backfillRefs(ctx context.Context) error {
	rows, err := d.conn.QueryContext(ctx, "SELECT event_id, refs_json FROM events WHERE refs_json IS NOT NULL AND refs_json != '[]';")
	if err != nil {
		return err
	}
	type entry struct{ id, raw string }
	var entries []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.id, &e.raw); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	tx, err := d.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range entries {
		for _, ref := range stringArray(e.raw) {
			if ref = trim(ref); ref != "" {
				if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO event_refs (event_id, ref) VALUES (?, ?)", bindArgs([]any{e.id, ref})...); err != nil {
					return err
				}
			}
		}
	}
	return tx.Commit()
}
