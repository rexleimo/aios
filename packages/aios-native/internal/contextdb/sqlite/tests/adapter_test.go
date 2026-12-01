package sqlite_test

import (
	"context"
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	cache "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
)

type rawDB = *sql.DB

func checkRaw(t *testing.T, path string, fn func(rawDB)) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	fn(db)
}

func assertScalar(t *testing.T, db rawDB, query string, want any) {
	t.Helper()
	var got any
	if err := db.QueryRow(query).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %v (%T), want %v (%T)", query, got, got, want, want)
	}
}

func TestLazyOpenUpsertConflictsAndRecreate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nested", "cache.sqlite")
	db, err := cache.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("Open eagerly created parent directory: %v", err)
	}
	if err = db.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if err = db.UpsertEvent(ctx, event("first", 1, 10, "kind", "original", []string{"old"})); err != nil {
		t.Fatal(err)
	}
	if err = db.UpsertEvent(ctx, event("different-id", 1, 11, "kind", "conflict", []string{})); err == nil {
		t.Fatal("missing UNIQUE(session_id,seq) conflict")
	}
	update := event("first", 99, 20, "kind", "updated", []string{"new"})
	update["sessionId"] = "different-session"
	if err = db.UpsertEvent(ctx, update); err != nil {
		t.Fatal(err)
	}
	got, err := db.EventByID(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	if got["sessionId"] != "s1" || got["seq"] != float64(1) || got["text"] != "updated" {
		t.Fatalf("conflict projection: %#v", got)
	}
	rows, err := db.SearchEvents(ctx, contextdb.SearchOptions{Refs: []string{"old"}, Limit: 20})
	if err != nil || len(rows) != 0 {
		t.Fatalf("stale event refs: %v %v", rows, err)
	}
	cp := checkpoint("cp", 1, 10, "done", "checkpoint")
	if err = db.UpsertCheckpoint(ctx, cp); err != nil {
		t.Fatal(err)
	}
	cp["checkpointId"] = "different-cp"
	if err = db.UpsertCheckpoint(ctx, cp); err == nil {
		t.Fatal("missing checkpoint sequence conflict")
	}
	checkRaw(t, path, func(raw rawDB) {
		assertScalar(t, raw, "PRAGMA journal_mode", "wal")
		assertScalar(t, raw, "SELECT json_extract('{\"present\":true}', '$.present')", int64(1))
		assertScalar(t, raw, "SELECT COUNT(*) FROM events_fts WHERE events_fts MATCH 'updated*'", int64(1))
		assertScalar(t, raw, "SELECT COUNT(*) FROM event_refs WHERE ref='new'", int64(1))
		if _, err := raw.Exec("CREATE TABLE unrelated (value TEXT); INSERT INTO unrelated VALUES ('keep');"); err != nil {
			t.Fatal(err)
		}
	})
	if err = db.Recreate(ctx); err != nil {
		t.Fatal(err)
	}
	counts, err := db.Counts(ctx)
	if err != nil || counts != (contextdb.IndexCounts{}) {
		t.Fatalf("recreated counts: %v %v", counts, err)
	}
	checkRaw(t, path, func(raw rawDB) { assertScalar(t, raw, "SELECT value FROM unrelated", "keep") })
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = db.Ensure(ctx); err != nil {
		t.Fatalf("reopen after close: %v", err)
	}
}

func TestFiniteLimitNormalizationAndJSONPreservation(t *testing.T) {
	ctx := context.Background()
	db, _ := cache.Open(filepath.Join(t.TempDir(), "cache.sqlite"))
	defer db.Close()
	for i := 1; i <= 25; i++ {
		e := event(string(rune('a'+i)), i, i, "note", "record", []string{})
		e["turn"] = record{"unknown": []any{nil, true, "value"}}
		if err := db.UpsertEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		limit float64
		count int
	}{{0, 1}, {-10, 1}, {2.99, 2}, {math.NaN(), 20}, {math.Inf(1), 20}, {math.Inf(-1), 20}} {
		rows, err := db.SearchEvents(ctx, contextdb.SearchOptions{Limit: test.limit})
		if err != nil || len(rows) != test.count {
			t.Fatalf("limit %v: count=%d error=%v", test.limit, len(rows), err)
		}
		if _, ok := rows[0]["turn"].(map[string]any)["unknown"]; !ok {
			t.Fatal("unknown turn key lost")
		}
	}
	if _, err := db.SearchEvents(ctx, contextdb.SearchOptions{Limit: 1e30}); err == nil {
		t.Fatal("huge REAL limit must match SQLite datatype mismatch")
	}
}

func TestBusyTimeoutUsesRealSQLiteLock(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "locked.sqlite")
	db, _ := cache.Open(path)
	defer db.Close()
	if err := db.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	checkRaw(t, path, func(raw rawDB) {
		if _, err := raw.Exec("BEGIN IMMEDIATE;"); err != nil {
			t.Fatal(err)
		}
		defer raw.Exec("ROLLBACK;")
		start := time.Now()
		err := db.UpsertEvent(ctx, event("locked", 1, 1, "note", "blocked write", []string{}))
		elapsed := time.Since(start)
		if err == nil {
			t.Fatal("write ignored real SQLite reserved lock")
		}
		if elapsed < 4500*time.Millisecond || elapsed > 10*time.Second {
			t.Fatalf("busy_timeout=5000 elapsed %s: %v", elapsed, err)
		}
	})
	if err := db.UpsertEvent(ctx, event("unlocked", 1, 1, "note", "write succeeds", []string{})); err != nil {
		t.Fatal(err)
	}
}
