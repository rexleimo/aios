package sqlite_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	cache "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
)

func TestLegacyMigrationBackfillAndMalformedRows(t *testing.T) {
	jsPath, goPath := filepath.Join(t.TempDir(), "legacy-js.sqlite"), filepath.Join(t.TempDir(), "legacy-go.sqlite")
	legacy := `DELETE FROM events_fts; DELETE FROM checkpoints_fts; DELETE FROM event_refs;
ALTER TABLE events DROP COLUMN turn_json;
ALTER TABLE checkpoints DROP COLUMN verification_result;
ALTER TABLE checkpoints DROP COLUMN retry_count;
ALTER TABLE checkpoints DROP COLUMN failure_category;
ALTER TABLE checkpoints DROP COLUMN elapsed_ms;
ALTER TABLE checkpoints DROP COLUMN cost_json;
ALTER TABLE checkpoints DROP COLUMN telemetry_json;
UPDATE events SET refs_json = '[" legacy ", 1, true, null, {}, "src/exact.ts"]', refs_flat = '| legacy |src/exact.ts|' WHERE event_id = 'e-turn';
UPDATE events SET refs_json = 'broken json' WHERE event_id = 'e-ref';
UPDATE sessions SET tags_json = '["kept", null, 123, {"discard":true}]' WHERE session_id = 's1';`
	setup := append(fixture(), record{"op": "sql", "sql": legacy})
	node(t, jsPath, setup)
	node(t, goPath, setup)
	read := append(reads(), record{"op": "events", "options": record{"refs": []string{"legacy"}}},
		record{"op": "events", "options": record{"refs": []string{"1"}}})
	want := node(t, jsPath, read)
	same(t, native(t, goPath, read), want)
	same(t, node(t, goPath, read), want)
	// Repeated Ensure must not duplicate FTS documents or reference rows.
	same(t, native(t, goPath, read), want)
	checkRaw(t, goPath, func(db rawDB) {
		assertScalar(t, db, "SELECT COUNT(*) FROM events_fts", int64(4))
		assertScalar(t, db, "SELECT COUNT(*) FROM checkpoints_fts", int64(3))
		assertScalar(t, db, "SELECT COUNT(*) FROM event_refs WHERE event_id='e-turn' AND ref='legacy'", int64(1))
		assertScalar(t, db, "SELECT COUNT(*) FROM pragma_table_info('events') WHERE name='turn_json'", int64(1))
		assertScalar(t, db, "SELECT COUNT(*) FROM pragma_table_info('checkpoints') WHERE name IN ('verification_result','retry_count','failure_category','elapsed_ms','cost_json','telemetry_json')", int64(6))
	})
}

func TestTelemetryLegacyProjectionAndFTSErrorFallback(t *testing.T) {
	jsPath, goPath := filepath.Join(t.TempDir(), "js.sqlite"), filepath.Join(t.TempDir(), "go.sqlite")
	mutation := `UPDATE events SET turn_json='[]' WHERE event_id='e-turn';
UPDATE checkpoints SET telemetry_json='broken', verification_result='failed', retry_count=0,
 failure_category='category', elapsed_ms=45.5, cost_json='{"future":true}' WHERE checkpoint_id='c-summary';
UPDATE checkpoints SET telemetry_json='{}', verification_result='should-be-overridden' WHERE checkpoint_id='c-status';
UPDATE checkpoints SET telemetry_json='[]', retry_count=-1, elapsed_ms=-9, cost_json='[]' WHERE checkpoint_id='c-cjk';
DROP TABLE events_fts; CREATE TABLE events_fts (event_id, kind, text, refs);
DROP TABLE checkpoints_fts; CREATE TABLE checkpoints_fts (checkpoint_id, status, summary, next_actions, artifacts, failure_category);`
	setup := append(fixture(), record{"op": "sql", "sql": mutation})
	node(t, jsPath, setup)
	node(t, goPath, setup)
	read := reads()
	want := node(t, jsPath, read)
	same(t, native(t, goPath, read), want)
	same(t, node(t, goPath, read), want)
	// LIKE fallback ORs tokens and follows recency, unlike weighted FTS.
	got := native(t, goPath, []record{{"op": "events", "options": record{"query": "nebula"}}})
	ids := []string{}
	for _, row := range got[0].([]any) {
		ids = append(ids, row.(map[string]any)["eventId"].(string))
	}
	same(t, ids, []string{"e-ref", "e-text", "e-kind"})
}

func TestCorruptCacheRecreationMatchesNode(t *testing.T) {
	ctx := context.Background()
	jsPath, goPath := filepath.Join(t.TempDir(), "js.sqlite"), filepath.Join(t.TempDir(), "go.sqlite")
	for _, path := range []string{jsPath, goPath} {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := os.WriteFile(path+suffix, []byte("corrupt disposable sidecar"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	db, _ := cache.Open(goPath)
	if err := db.Ensure(ctx); err == nil {
		t.Fatal("Ensure reported success for corrupt database")
	}
	if err := db.Recreate(ctx); err != nil {
		t.Fatal(err)
	}
	db.Close()
	_, err := nodeResult(t, jsPath, []record{{"op": "recreate"}})
	if err != nil {
		if runtime.GOOS != "windows" || !strings.Contains(err.Error(), "EBUSY") {
			t.Fatal(err)
		}
		t.Log("Observed TS oracle limitation: failed PRAGMA leaves uncached DatabaseSync open, corrupt-cache unlink returns EBUSY on Windows")
	} else {
		same(t, native(t, goPath, reads()), node(t, jsPath, reads()))
	}
	counts := native(t, goPath, []record{{"op": "counts"}})
	same(t, counts, []any{map[string]any{"sessions": float64(0), "events": float64(0), "checkpoints": float64(0)}})
	// Node can read the native-recreated database and subsequent native writes.
	native(t, goPath, fixture())
	same(t, native(t, goPath, reads()), node(t, goPath, reads()))
}
