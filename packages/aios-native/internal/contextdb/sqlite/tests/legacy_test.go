package sqlite_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	cache "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
)

func TestLegacyMigrationBackfillAndMalformedRows(t *testing.T) {
	goPath := filepath.Join(t.TempDir(), "legacy-go.sqlite")
	native(t, goPath, fixture())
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
	execRawSQL(t, goPath, legacy)

	// Reopening runs schema migration and FTS/ref backfill cleanly.
	read := []record{
		{"op": "counts"},
		{"op": "latest", "agent": "codex", "project": "p1"},
		{"op": "get", "id": "e-turn"},
		{"op": "get", "id": "e-ref"},
		{"op": "events", "options": record{"refs": []string{"legacy"}}},
		{"op": "events", "options": record{"refs": []string{"src/exact.ts"}}},
		{"op": "events", "options": record{"query": "nebula"}},
		{"op": "checkpoints", "options": record{"query": "nebula"}},
	}
	first := native(t, goPath, read)
	// Repeated Ensure must be idempotent and never duplicate FTS or ref rows.
	second := native(t, goPath, read)
	same(t, second, first)

	same(t, first[0], map[string]any{"sessions": float64(2), "events": float64(4), "checkpoints": float64(3)})
	same(t, first[1].(map[string]any)["tags"], []any{"kept"})
	same(t, first[2].(map[string]any)["refs"], []any{" legacy ", "src/exact.ts"})
	if _, hasTurn := first[2].(map[string]any)["turn"]; hasTurn {
		t.Fatalf("dropped turn_json should project without turn field: %#v", first[2])
	}
	same(t, first[3].(map[string]any)["refs"], []any{})
	same(t, rowIDs(t, first[4], "eventId"), []string{"e-turn"})
	same(t, rowIDs(t, first[5], "eventId"), []string{"e-turn"})
	same(t, rowIDs(t, first[6], "eventId"), []string{"e-kind", "e-ref", "e-text"})
	same(t, rowIDs(t, first[7], "checkpointId"), []string{"c-status", "c-summary"})

	checkRaw(t, goPath, func(db rawDB) {
		assertScalar(t, db, "SELECT COUNT(*) FROM events_fts", int64(4))
		assertScalar(t, db, "SELECT COUNT(*) FROM checkpoints_fts", int64(3))
		assertScalar(t, db, "SELECT COUNT(*) FROM event_refs WHERE event_id='e-turn' AND ref='legacy'", int64(1))
		assertScalar(t, db, "SELECT COUNT(*) FROM pragma_table_info('events') WHERE name='turn_json'", int64(1))
		assertScalar(t, db, "SELECT COUNT(*) FROM pragma_table_info('checkpoints') WHERE name IN ('verification_result','retry_count','failure_category','elapsed_ms','cost_json','telemetry_json')", int64(6))
	})
}

func TestTelemetryLegacyProjectionAndFTSErrorFallback(t *testing.T) {
	goPath := filepath.Join(t.TempDir(), "go.sqlite")
	native(t, goPath, fixture())
	mutation := `UPDATE events SET turn_json='[]' WHERE event_id='e-turn';
UPDATE checkpoints SET telemetry_json='broken', verification_result='failed', retry_count=0,
 failure_category='category', elapsed_ms=45.5, cost_json='{"future":true}' WHERE checkpoint_id='c-summary';
UPDATE checkpoints SET telemetry_json='{}', verification_result='should-be-overridden' WHERE checkpoint_id='c-status';
UPDATE checkpoints SET telemetry_json='[]', retry_count=-1, elapsed_ms=-9, cost_json='[]' WHERE checkpoint_id='c-cjk';
DROP TABLE events_fts; CREATE TABLE events_fts (event_id, kind, text, refs);
DROP TABLE checkpoints_fts; CREATE TABLE checkpoints_fts (checkpoint_id, status, summary, next_actions, artifacts, failure_category);`
	execRawSQL(t, goPath, mutation)

	out := native(t, goPath, []record{
		{"op": "get", "id": "e-turn"},
		{"op": "checkpoints", "options": record{"limit": 10}},
		{"op": "events", "options": record{"query": "nebula"}},
		{"op": "checkpoints", "options": record{"query": "category"}},
	})
	// Non-object turn_json is omitted.
	if _, hasTurn := out[0].(map[string]any)["turn"]; hasTurn {
		t.Fatalf("array turn_json must be omitted: %#v", out[0])
	}
	byCP := map[string]map[string]any{}
	for _, item := range out[1].([]any) {
		m := item.(map[string]any)
		byCP[m["checkpointId"].(string)] = m
	}
	// Broken telemetry_json falls back to legacy columns.
	same(t, byCP["c-summary"]["telemetry"], map[string]any{
		"verification":    map[string]any{"result": "failed"},
		"retryCount":      float64(0),
		"failureCategory": "category",
		"elapsedMs":       45.5,
		"cost":            map[string]any{"future": true},
	})
	// Valid JSON object telemetry_json overrides legacy columns.
	same(t, byCP["c-status"]["telemetry"], map[string]any{})
	// Non-object telemetry_json with negative/invalid legacy columns omits telemetry.
	if _, hasTel := byCP["c-cjk"]["telemetry"]; hasTel {
		t.Fatalf("invalid telemetry with negative legacy fields must be omitted: %#v", byCP["c-cjk"])
	}
	// LIKE fallback ORs tokens and follows recency, unlike weighted FTS.
	same(t, rowIDs(t, out[2], "eventId"), []string{"e-ref", "e-text", "e-kind"})
	same(t, rowIDs(t, out[3], "checkpointId"), []string{"c-summary"})
}

func TestCorruptCacheRecreation(t *testing.T) {
	ctx := context.Background()
	goPath := filepath.Join(t.TempDir(), "go.sqlite")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.WriteFile(goPath+suffix, []byte("corrupt disposable sidecar"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	db, err := cache.Open(goPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Ensure(ctx); err == nil {
		t.Fatal("Ensure reported success for corrupt database")
	}
	if err := db.Recreate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	counts := native(t, goPath, []record{{"op": "counts"}})
	same(t, counts, []any{map[string]any{"sessions": float64(0), "events": float64(0), "checkpoints": float64(0)}})

	// Recreated database supports full write/read lifecycle.
	native(t, goPath, fixture())
	after := native(t, goPath, []record{
		{"op": "counts"},
		{"op": "events", "options": record{"query": "nebula"}},
	})
	same(t, after[0], map[string]any{"sessions": float64(2), "events": float64(4), "checkpoints": float64(3)})
	same(t, rowIDs(t, after[1], "eventId"), []string{"e-kind", "e-ref", "e-text"})
}
