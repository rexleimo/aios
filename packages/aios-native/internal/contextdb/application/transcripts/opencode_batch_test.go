package transcripts

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func createScopedOpenCodeFixture(t *testing.T, path, workspace, other string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	statements := []string{
		`PRAGMA journal_mode = WAL`,
		`PRAGMA wal_autocheckpoint = 0`,
		`CREATE TABLE session (id TEXT PRIMARY KEY, directory TEXT, project_id TEXT)`,
		`CREATE TABLE message (id TEXT PRIMARY KEY, session_id TEXT, time_created INTEGER, time_updated INTEGER, data TEXT)`,
		`CREATE TABLE part (id TEXT PRIMARY KEY, message_id TEXT, session_id TEXT, time_created INTEGER, time_updated INTEGER, data TEXT)`,
		`INSERT INTO session VALUES ('s-ws', '` + filepath.ToSlash(workspace) + `', 'proj-ws')`,
		`INSERT INTO session VALUES ('s-other', '` + filepath.ToSlash(other) + `', 'proj-other')`,
		`INSERT INTO message VALUES ('m1','s-ws',1000,1000,'{"role":"user"}')`,
		`INSERT INTO message VALUES ('m2','s-other',1000,1000,'{"role":"user"}')`,
		`INSERT INTO part VALUES ('p1','m1','s-ws',1000,1000,'{"type":"text","text":"workspace row"}')`,
		`INSERT INTO part VALUES ('p2','m2','s-other',1000,1000,'{"type":"text","text":"other workspace row"}')`,
	}
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("fixture %q: %v", stmt, err)
		}
	}
}

func TestOpenCodeSyncFiltersByWorkspaceAndReadsWAL(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "ws")
	other := filepath.Join(root, "other")
	path := filepath.Join(root, "opencode.db")
	createScopedOpenCodeFixture(t, path, workspace, other)
	// Keep the WAL writer open so rows are still only in the -wal file when read.
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	prev := Cursor{Client: "opencode", Kind: "sqlite"}
	records, losses, next, err := syncOpenCodeScoped(context.Background(), "opencode", path, workspace, prev, DefaultMaxRecordBytes, time.Now, openCodeBatchLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(losses) != 0 || len(records) != 1 || records[0].Text != "workspace row" {
		t.Fatalf("expected only workspace row, got records=%#v losses=%#v", records, losses)
	}
	if next.Seq == 0 || next.Kind != "sqlite" {
		t.Fatalf("cursor did not advance: %+v", next)
	}
}

func TestOpenCodeWorkspaceFilterViaProjectDirectory(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "ws")
	other := filepath.Join(root, "other")
	path := filepath.Join(root, "opencode.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE TABLE session (id TEXT PRIMARY KEY, project_id TEXT)`,
		`CREATE TABLE project_directory (project_id TEXT, directory TEXT)`,
		`CREATE TABLE message (id TEXT PRIMARY KEY, session_id TEXT, time_created INTEGER, time_updated INTEGER, data TEXT)`,
		`CREATE TABLE part (id TEXT PRIMARY KEY, message_id TEXT, session_id TEXT, time_created INTEGER, time_updated INTEGER, data TEXT)`,
		`INSERT INTO session VALUES ('s-ws', 'proj-ws')`,
		`INSERT INTO session VALUES ('s-other', 'proj-other')`,
		`INSERT INTO project_directory VALUES ('proj-ws', '` + filepath.ToSlash(workspace) + `')`,
		`INSERT INTO project_directory VALUES ('proj-other', '` + filepath.ToSlash(other) + `')`,
		`INSERT INTO message VALUES ('m1','s-ws',1000,1000,'{"role":"user"}')`,
		`INSERT INTO message VALUES ('m2','s-other',1000,1000,'{"role":"user"}')`,
		`INSERT INTO part VALUES ('p1','m1','s-ws',1000,1000,'{"type":"text","text":"ws via project dir"}')`,
		`INSERT INTO part VALUES ('p2','m2','s-other',1000,1000,'{"type":"text","text":"other via project dir"}')`,
	}
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("fixture %q: %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	records, _, _, err := syncOpenCodeScoped(context.Background(), "opencode", path, workspace, Cursor{Kind: "sqlite"}, DefaultMaxRecordBytes, time.Now, openCodeBatchLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Text != "ws via project dir" {
		t.Fatalf("project_directory filter failed: %#v", records)
	}
}

func TestOpenCodeSyncBatchesWithLimitAndAdvancesCursor(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "large.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE message (id TEXT PRIMARY KEY, session_id TEXT, time_created INTEGER, time_updated INTEGER, data TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE part (id TEXT PRIMARY KEY, message_id TEXT, session_id TEXT, time_created INTEGER, time_updated INTEGER, data TEXT)`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	const total = 520
	for i := 0; i < total; i++ {
		msgID := fmt.Sprintf("m%04d", i)
		if _, err := tx.Exec(`INSERT INTO message VALUES (?,?,?,?,?)`, msgID, "s1", 1000+i, 1000+i, `{"role":"user"}`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO part VALUES (?,?,?,?,?,?)`, fmt.Sprintf("p%04d", i), msgID, "s1", 1000+i, 1000+i, fmt.Sprintf(`{"type":"text","text":"row %d"}`, i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	db.Close()

	ctx := context.Background()
	derived := filepath.Join(root, "derived")
	sources := []SourceSpec{{Client: "opencode", Path: path}}
	first, err := Sync(ctx, root, Options{Sources: sources, DerivedRoot: derived})
	if err != nil {
		t.Fatal(err)
	}
	if first.Appended != openCodeBatchLimit {
		t.Fatalf("first sync should stop at batch limit %d, got %+v", openCodeBatchLimit, first)
	}
	cursors := loadCursors(filepath.Join(derived, "cursors.json"))
	if len(cursors) != 1 {
		t.Fatalf("expected one cursor, got %#v", cursors)
	}
	for _, cursor := range cursors {
		if cursor.Seq != openCodeBatchLimit {
			t.Fatalf("first cursor should sit at batch limit, got %+v", cursor)
		}
	}
	second, err := Sync(ctx, root, Options{Sources: sources, DerivedRoot: derived})
	if err != nil {
		t.Fatal(err)
	}
	if second.Appended != total-openCodeBatchLimit {
		t.Fatalf("second sync should append remaining rows, got %+v", second)
	}
	third, err := Sync(ctx, root, Options{Sources: sources, DerivedRoot: derived})
	if err != nil {
		t.Fatal(err)
	}
	if third.Appended != 0 || third.Parsed != 0 {
		t.Fatalf("third sync should be no-op, got %+v", third)
	}
	rows, err := Query(derived, QueryOptions{Client: "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != total {
		t.Fatalf("expected %d unique rows, got %d", total, len(rows))
	}
}
