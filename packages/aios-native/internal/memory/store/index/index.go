// Package index owns the rebuildable Memo derived index at
// .aios/memo/.derived/index.sqlite. Canonical events.jsonl remains the source
// of truth; the index is deleted and rebuilt whenever it is missing, corrupt,
// or its schema version/fingerprint no longer matches.
package index

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	_ "modernc.org/sqlite"
)

const SchemaVersion = "4"

type Index struct {
	Path string
	db   *sql.DB
}

type AccessStat struct {
	EventID    string `json:"eventId"`
	Count      int64  `json:"accessCount"`
	LastAccess string `json:"lastAccessedAt"`
}

func pathFor(memoRoot string) string {
	return filepath.Join(memoRoot, ".derived", "index.sqlite")
}

// Exists reports whether a derived index file is already present.
func Exists(memoRoot string) bool {
	info, err := os.Stat(pathFor(memoRoot))
	return err == nil && !info.IsDir()
}

// Open opens the derived index, removing a corrupt or schema-mismatched file.
func Open(memoRoot string) (*Index, error) {
	path := pathFor(memoRoot)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	idx := &Index{Path: path}
	if err := idx.open(); err != nil {
		_ = idx.closeDB()
		_ = os.Remove(path)
		_ = os.Remove(path + "-wal")
		_ = os.Remove(path + "-shm")
		if retryErr := idx.open(); retryErr != nil {
			return nil, retryErr
		}
	}
	return idx, nil
}

func (i *Index) open() error {
	// The derived index is rebuildable from canonical events, and access counters
	// are best-effort telemetry; disabling fsync avoids per-search WAL sync cost.
	dsn := i.Path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(OFF)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	i.db = db
	if _, err := db.Exec(schemaSQL + embeddingSchemaSQL); err != nil {
		return err
	}
	var version string
	err = db.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version)
	if err == sql.ErrNoRows {
		_, err = db.Exec(`INSERT INTO meta(key, value) VALUES ('schema_version', ?)`, SchemaVersion)
		return err
	}
	if err != nil {
		return err
	}
	if version != SchemaVersion {
		return fmt.Errorf("derived index schema mismatch: %s != %s", version, SchemaVersion)
	}
	return db.Ping()
}

func (i *Index) closeDB() error {
	if i.db != nil {
		err := i.db.Close()
		i.db = nil
		return err
	}
	return nil
}

func (i *Index) Close() error { return i.closeDB() }

// Fingerprint reads the stored canonical-source fingerprint.
func (i *Index) Fingerprint() string {
	var value string
	if err := i.db.QueryRow(`SELECT value FROM meta WHERE key = 'source_fingerprint'`).Scan(&value); err != nil {
		return ""
	}
	return value
}

// Matches reports whether the index was built from this canonical fingerprint.
func (i *Index) Matches(fingerprint string) bool {
	return fingerprint != "" && i.Fingerprint() == fingerprint
}

type indexRow struct {
	EventID      string
	Seq          float64
	TS           string
	TSEpoch      float64
	SpaceKey     string
	Scope        string
	Agent        string
	Trust        string
	IsSuperseded bool
	Raw          string
}

func numeric(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	default:
		return 0
	}
}

func text(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

type existingRow struct {
	raw          string
	isSuperseded bool
}

func eventIDFor(event store.Event, ordinal int, encoded []byte) string {
	if id := text(event["eventId"]); id != "" {
		return id
	}
	sum := sha256.Sum256(encoded)
	return fmt.Sprintf("_idless:%d:%x", ordinal, sum[:8])
}

// supersededFlags resolves authorized supersede links across the full event
// set so SQL can exclude invalidated rows before applying the candidate LIMIT.
func supersededFlags(events []store.Event) []bool {
	flags := make([]bool, len(events))
	resolved := store.FilterTemporal(events, "", true)
	for i, row := range resolved {
		if text(row["supersededBy"]) != "" || text(row["invalidAt"]) != "" {
			flags[i] = true
		}
	}
	return flags
}

// Sync updates the derived index to match events without dropping access
// statistics for rows that already existed.
func (i *Index) Sync(ctx context.Context, events []store.Event, fingerprint string) error {
	tx, err := i.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	existing := map[string]existingRow{}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, event_json, is_superseded FROM events`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, raw string
		var superseded int
		if err := rows.Scan(&id, &raw, &superseded); err != nil {
			rows.Close()
			return err
		}
		existing[id] = existingRow{raw: raw, isSuperseded: superseded != 0}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	seen := map[string]bool{}
	idlessOrdinal := 0
	superseded := supersededFlags(events)
	for index, event := range events {
		if err := ctx.Err(); err != nil {
			return err
		}
		encoded, err := json.Marshal(event)
		if err != nil {
			return err
		}
		id := eventIDFor(event, idlessOrdinal, encoded)
		if text(event["eventId"]) == "" {
			idlessOrdinal++
		}
		seen[id] = true
		raw := string(encoded)
		previous, existed := existing[id]
		if existed && previous.raw == raw && previous.isSuperseded == superseded[index] {
			continue
		}
		if existed && previous.raw == raw {
			if _, err := tx.ExecContext(ctx, `UPDATE events SET is_superseded = ? WHERE event_id = ?`, superseded[index], id); err != nil {
				return err
			}
			existing[id] = existingRow{raw: raw, isSuperseded: superseded[index]}
			continue
		}
		tsEpoch := numeric(event["tsEpoch"])
		row := indexRow{
			EventID: id, Seq: numeric(event["seq"]), TS: text(event["ts"]), TSEpoch: tsEpoch,
			SpaceKey: text(event["spaceKey"]), Scope: text(event["scope"]), Agent: text(event["agent"]),
			Trust: text(event["trustClass"]), IsSuperseded: superseded[index], Raw: raw,
		}
		if row.Trust == "" {
			row.Trust = "model_generated"
		}
		if existed {
			if _, err := tx.ExecContext(ctx, `UPDATE events SET seq = ?, ts = ?, ts_epoch = ?, space_key = ?, scope = ?, agent = ?, trust_class = ?, is_superseded = ?, event_json = ? WHERE event_id = ?`,
				row.Seq, row.TS, row.TSEpoch, row.SpaceKey, row.Scope, row.Agent, row.Trust, row.IsSuperseded, row.Raw, row.EventID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM events_fts WHERE event_id = ?`, id); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `INSERT INTO events(event_id, seq, ts, ts_epoch, space_key, scope, agent, trust_class, is_superseded, event_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, row.EventID, row.Seq, row.TS, row.TSEpoch, row.SpaceKey, row.Scope, row.Agent, row.Trust, row.IsSuperseded, row.Raw); err != nil {
			return err
		}
		existing[id] = existingRow{raw: raw, isSuperseded: superseded[index]}
		textBody := text(event["text"])
		refs := strings.Join(store.Refs(event["refs"]), " ")
		grams := cjkBigrams(textBody + " " + refs)
		if _, err := tx.ExecContext(ctx, `INSERT INTO events_fts(event_id, text, refs, grams) VALUES (?, ?, ?, ?)`, id, textBody, refs, grams); err != nil {
			return err
		}
	}
	for id := range existing {
		if seen[id] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE event_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM events_fts WHERE event_id = ?`, id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key, value) VALUES ('source_fingerprint', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, fingerprint); err != nil {
		return err
	}
	return tx.Commit()
}
