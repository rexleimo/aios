// Package sqlite implements ContextDB's rebuildable SQLite sidecar. Session
// files remain authoritative; this package only maps already normalized records.
package sqlite

import (
	"context"
	"database/sql"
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
