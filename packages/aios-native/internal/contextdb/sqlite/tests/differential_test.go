package sqlite_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	cache "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
)

type record = contextdb.Record

func execRawSQL(t *testing.T, path, sqlStmt string) {
	t.Helper()
	checkRaw(t, path, func(raw rawDB) {
		if _, err := raw.Exec(sqlStmt); err != nil {
			t.Fatalf("exec raw SQL: %v", err)
		}
	})
}

func native(t *testing.T, path string, ops []record) []any {
	t.Helper()
	db, err := cache.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	out := []any{}
	for _, op := range ops {
		var result any
		var err error
		row, _ := op["row"].(map[string]any)
		id, _ := op["id"].(string)
		var options contextdb.SearchOptions
		options.Limit = 20
		if raw, ok := op["options"]; ok {
			b, _ := json.Marshal(raw)
			if err = json.Unmarshal(b, &options); err != nil {
				t.Fatal(err)
			}
		}
		switch op["op"] {
		case "ensure":
			err = db.Ensure(ctx)
		case "recreate":
			err = db.Recreate(ctx)
		case "session":
			err = db.UpsertSession(ctx, row)
		case "event":
			err = db.UpsertEvent(ctx, row)
		case "checkpoint":
			err = db.UpsertCheckpoint(ctx, row)
		case "latest":
			agent, _ := op["agent"].(string)
			project, _ := op["project"].(string)
			result, err = db.LatestSession(ctx, agent, project)
		case "seqs":
			var seq contextdb.IndexedSeqs
			seq, err = db.IndexedSeqs(ctx, id)
			result = record{"eventSeq": seq.EventSeq, "checkpointSeq": seq.CheckpointSeq}
		case "events":
			result, err = db.SearchEvents(ctx, options)
		case "checkpoints":
			result, err = db.SearchCheckpoints(ctx, options)
		case "get":
			result, err = db.EventByID(ctx, id)
		case "counts":
			var counts contextdb.IndexCounts
			counts, err = db.Counts(ctx)
			result = record{"sessions": counts.Sessions, "events": counts.Events, "checkpoints": counts.Checkpoints}
		default:
			t.Fatalf("unknown native operation: %v", op)
		}
		if err != nil {
			t.Fatalf("%v: %v", op, err)
		}
		out = append(out, result)
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func same(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := json.MarshalIndent(got, "", "  ")
		w, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("mismatch\ngot: %s\nwant: %s", g, w)
	}
}

func rowIDs(t *testing.T, raw any, key string) []string {
	t.Helper()
	rows, ok := raw.([]any)
	if !ok {
		t.Fatalf("expected []any, got %T", raw)
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		m, ok := row.(map[string]any)
		if !ok {
			t.Fatalf("expected map row, got %T", row)
		}
		ids = append(ids, m[key].(string))
	}
	return ids
}

func event(id string, seq, epoch int, kind, text string, refs []string) record {
	return record{"eventId": id, "sessionId": "s1", "seq": seq, "ts": "2026-11-27T00:00:00Z", "tsEpoch": epoch,
		"project": "p1", "agent": "codex", "role": "assistant", "kind": kind, "text": text, "refs": refs, "textHash": "hash", "signatureHash": "signature"}
}

func checkpoint(id string, seq, epoch int, status, summary string) record {
	return record{"checkpointId": id, "sessionId": "s1", "seq": seq, "ts": "2026-11-27T00:00:00Z", "tsEpoch": epoch,
		"project": "p1", "agent": "codex", "status": status, "summary": summary, "nextActions": []string{}, "artifacts": []string{}}
}

func fixture() []record {
	turn := event("e-turn", 4, 400, "note", "中文检索 mixed 한국어 カタカナ", []string{" src/a.ts ", "src/ab.ts", "", "src/a.ts", "\ufeffbom\ufeff"})
	turn["turn"] = record{"unknown": record{"nested": []any{nil, true, "雪"}}, "role": "preserve-me"}
	cp := checkpoint("c-summary", 1, 100, "done", "nebula filler")
	cp["telemetry"] = record{"verification": record{"result": "passed", "future": 7}, "retryCount": 2, "elapsedMs": 123.5,
		"failureCategory": "network", "cost": record{"usd": 0.25, "future": "kept"}, "unknown": []any{1, nil}}
	return []record{
		{"op": "session", "row": record{"sessionId": "s1", "agent": "codex", "project": "p1", "goal": "first", "tags": []string{"go", "中文"}, "createdAt": "2026-01-01", "updatedAt": "2026-01-02"}},
		{"op": "session", "row": record{"sessionId": "s2", "agent": "codex", "project": "p2", "goal": "second", "tags": []string{}, "createdAt": "2026-01-03", "updatedAt": "2026-01-04"}},
		{"op": "event", "row": event("e-kind", 1, 100, "nebula", "filler filler", []string{})},
		{"op": "event", "row": event("e-text", 2, 200, "note", "nebula filler", []string{})},
		{"op": "event", "row": event("e-ref", 3, 300, "note", "filler", []string{"nebula"})},
		{"op": "event", "row": turn},
		{"op": "checkpoint", "row": cp},
		{"op": "checkpoint", "row": checkpoint("c-status", 2, 200, "nebula", "filler filler")},
		{"op": "checkpoint", "row": checkpoint("c-cjk", 3, 300, "blocked", "中文检索 telemetry")},
	}
}

func TestSQLiteCoreContractsRankingAndUpsert(t *testing.T) {
	goPath := filepath.Join(t.TempDir(), "go.sqlite")
	native(t, goPath, fixture())

	// Counts, indexed sequences, latest session lookup, and EventByID.
	meta := native(t, goPath, []record{
		{"op": "counts"},
		{"op": "seqs", "id": "s1"},
		{"op": "seqs", "id": "missing"},
		{"op": "latest", "agent": "codex"},
		{"op": "latest", "agent": "codex", "project": "p1"},
		{"op": "latest", "agent": "missing"},
		{"op": "get", "id": "e-turn"},
		{"op": "get", "id": "missing"},
	})
	same(t, meta[0], map[string]any{"sessions": float64(2), "events": float64(4), "checkpoints": float64(3)})
	same(t, meta[1], map[string]any{"eventSeq": float64(4), "checkpointSeq": float64(3)})
	same(t, meta[2], map[string]any{"eventSeq": float64(0), "checkpointSeq": float64(0)})
	same(t, meta[3].(map[string]any)["sessionId"], "s2")
	same(t, meta[4].(map[string]any)["sessionId"], "s1")
	same(t, meta[4].(map[string]any)["tags"], []any{"go", "中文"})
	same(t, meta[5], nil)
	same(t, meta[7], nil)
	turnRow := meta[6].(map[string]any)
	same(t, turnRow["refs"], []any{" src/a.ts ", "src/ab.ts", "", "src/a.ts", "\ufeffbom\ufeff"})
	same(t, turnRow["turn"], map[string]any{"unknown": map[string]any{"nested": []any{nil, true, "雪"}}, "role": "preserve-me"})

	// Weighted FTS5 BM25 ranking overrides recency.
	ranks := native(t, goPath, []record{
		{"op": "events", "options": record{"query": "nebula"}},
		{"op": "checkpoints", "options": record{"query": "nebula"}},
		{"op": "events", "options": record{"query": "neb"}},
		{"op": "events", "options": record{"query": "bula"}},
		{"op": "events", "options": record{"query": "NEBULA nebula", "limit": 2.9}},
	})
	same(t, rowIDs(t, ranks[0], "eventId"), []string{"e-kind", "e-ref", "e-text"})
	same(t, rowIDs(t, ranks[1], "checkpointId"), []string{"c-status", "c-summary"})
	same(t, rowIDs(t, ranks[2], "eventId"), []string{"e-kind", "e-ref", "e-text"})
	// Mid-word substring misses FTS prefix and falls back to recency-ordered LIKE.
	same(t, rowIDs(t, ranks[3], "eventId"), []string{"e-ref", "e-text", "e-kind"})
	same(t, rowIDs(t, ranks[4], "eventId"), []string{"e-kind", "e-ref"})

	// Unicode, filters, exact trimmed refs, telemetry search, and limit clamping.
	filtered := native(t, goPath, []record{
		{"op": "events", "options": record{"query": "中文检索"}},
		{"op": "checkpoints", "options": record{"query": "中文检索"}},
		{"op": "events", "options": record{"query": "한국어 カタカナ"}},
		{"op": "events", "options": record{"query": "!!! a I"}},
		{"op": "events", "options": record{"limit": 0}},
		{"op": "events", "options": record{"limit": -7}},
		{"op": "events", "options": record{"project": "p1", "sessionId": "s1", "role": "assistant", "kinds": []string{"note"}, "refs": []string{" src/a.ts "}}},
		{"op": "events", "options": record{"refs": []string{"src/a"}}},
		{"op": "events", "options": record{"refs": []string{" ", "\ufeffbom\ufeff"}}},
		{"op": "events", "options": record{"project": "absent", "query": "nebula"}},
		{"op": "checkpoints", "options": record{"statuses": []string{"blocked"}, "query": "检索"}},
		{"op": "checkpoints", "options": record{"query": "network"}},
		{"op": "events", "options": record{"query": "bula absent"}},
		{"op": "events", "options": record{"query": "the and"}},
	})
	same(t, rowIDs(t, filtered[0], "eventId"), []string{"e-turn"})
	same(t, rowIDs(t, filtered[1], "checkpointId"), []string{"c-cjk"})
	same(t, rowIDs(t, filtered[2], "eventId"), []string{"e-turn"})
	same(t, rowIDs(t, filtered[3], "eventId"), []string{"e-turn", "e-ref", "e-text", "e-kind"})
	same(t, rowIDs(t, filtered[4], "eventId"), []string{"e-turn"})
	same(t, rowIDs(t, filtered[5], "eventId"), []string{"e-turn"})
	same(t, rowIDs(t, filtered[6], "eventId"), []string{"e-turn"})
	same(t, rowIDs(t, filtered[7], "eventId"), []string{})
	same(t, rowIDs(t, filtered[8], "eventId"), []string{"e-turn"})
	same(t, rowIDs(t, filtered[9], "eventId"), []string{})
	same(t, rowIDs(t, filtered[10], "checkpointId"), []string{"c-cjk"})
	same(t, rowIDs(t, filtered[11], "checkpointId"), []string{"c-summary"})
	// LIKE fallback ORs tokens so "bula absent" still returns "bula" matches.
	same(t, rowIDs(t, filtered[12], "eventId"), []string{"e-ref", "e-text", "e-kind"})
	// Verify rich telemetry JSON is preserved verbatim on read.
	cpRow := filtered[11].([]any)[0].(map[string]any)
	same(t, cpRow["telemetry"], map[string]any{
		"verification":    map[string]any{"result": "passed", "future": float64(7)},
		"retryCount":      float64(2),
		"elapsedMs":       123.5,
		"failureCategory": "network",
		"cost":            map[string]any{"usd": 0.25, "future": "kept"},
		"unknown":         []any{float64(1), nil},
	})
	// Stopword-only queries with real tokens return no rows instead of the full table.
	same(t, rowIDs(t, filtered[13], "eventId"), []string{})

	// Upsert preserves immutable primary/identity fields while updating mutable fields and FTS/refs.
	updated := event("e-text", 90, 900, "updated", "replacement only", []string{"changed"})
	updated["sessionId"] = "must-not-replace-original"
	changedCP := checkpoint("c-summary", 90, 900, "updated", "replacement checkpoint")
	changedCP["sessionId"] = "must-not-replace-original"
	updateSession := record{"sessionId": "s1", "agent": "codex", "project": "p1", "goal": "changed", "tags": []string{}, "createdAt": "must-not-replace-original", "updatedAt": "2026-12-01"}
	native(t, goPath, []record{
		{"op": "event", "row": updated},
		{"op": "checkpoint", "row": changedCP},
		{"op": "session", "row": updateSession},
	})
	after := native(t, goPath, []record{
		{"op": "get", "id": "e-text"},
		{"op": "events", "options": record{"query": "nebula"}},
		{"op": "events", "options": record{"refs": []string{"changed"}}},
		{"op": "checkpoints", "options": record{"query": "nebula"}},
		{"op": "checkpoints", "options": record{"query": "replacement"}},
		{"op": "latest", "agent": "codex"},
	})
	gotEvent := after[0].(map[string]any)
	same(t, gotEvent["sessionId"], "s1")
	same(t, gotEvent["seq"], float64(2))
	same(t, gotEvent["text"], "replacement only")
	same(t, rowIDs(t, after[1], "eventId"), []string{"e-kind", "e-ref"})
	same(t, rowIDs(t, after[2], "eventId"), []string{"e-text"})
	same(t, rowIDs(t, after[3], "checkpointId"), []string{"c-status"})
	gotCP := after[4].([]any)[0].(map[string]any)
	same(t, gotCP["checkpointId"], "c-summary")
	same(t, gotCP["sessionId"], "s1")
	same(t, gotCP["seq"], float64(1))
	if _, hasTelemetry := gotCP["telemetry"]; hasTelemetry {
		t.Fatalf("updated checkpoint should clear omitted telemetry: %#v", gotCP)
	}
	latest := after[5].(map[string]any)
	same(t, latest["sessionId"], "s1")
	same(t, latest["createdAt"], "2026-01-01")
	same(t, latest["goal"], "changed")
}
