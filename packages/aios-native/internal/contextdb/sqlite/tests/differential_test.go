package sqlite_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	cache "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type record = contextdb.Record

func oracleRoot(t *testing.T) string {
	t.Helper()
	root := os.Getenv("CONTEXTDB_TS_ROOT")
	if root == "" {
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		for dir := cwd; ; dir = filepath.Dir(dir) {
			_, configErr := os.Stat(filepath.Join(dir, "config/standards.json"))
			_, sourceErr := os.Stat(filepath.Join(dir, "mcp-server/src/contextdb/store/sqlite.ts"))
			if configErr == nil && sourceErr == nil {
				root = dir
				break
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
		if root == "" {
			t.Fatalf("required SQLite TypeScript oracle repository not found above %s (need config/standards.json and mcp-server/src/contextdb/store/sqlite.ts); set CONTEXTDB_TS_ROOT for a sandbox", cwd)
		}
	}
	root, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"mcp-server/src/contextdb/store/sqlite.ts", "mcp-server/node_modules/tsx/dist/cli.mjs"} {
		path := filepath.Join(root, file)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("required SQLite TypeScript oracle file unavailable: %s: %v (install mcp-server development dependencies)", path, err)
		}
		if info.IsDir() {
			t.Fatalf("required SQLite TypeScript oracle file is a directory: %s", path)
		}
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatalf("required SQLite TypeScript oracle needs Node on PATH: %v", err)
	}
	return root
}

func node(t *testing.T, path string, ops []record) []any {
	t.Helper()
	out, err := nodeResult(t, path, ops)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func nodeResult(t *testing.T, path string, ops []record) ([]any, error) {
	t.Helper()
	root := oracleRoot(t)
	request := filepath.Join(t.TempDir(), "request.json")
	b, err := text16.Marshal(record{"path": path, "ops": ops})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(request, b, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", filepath.Join(root, "mcp-server/node_modules/tsx/dist/cli.mjs"), "oracle.mjs", request)
	cmd.Env = append(os.Environ(), "CONTEXTDB_TS_ROOT="+root)
	b, err = cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("Node oracle: %w\n%s", err, e.Stderr)
		}
		return nil, err
	}
	var out []any
	if err = text16.Unmarshal(b, &out); err != nil {
		t.Fatalf("oracle JSON: %v: %s", err, b)
	}
	return out, nil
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
			b, _ := text16.Marshal(raw)
			if err = text16.Unmarshal(b, &options); err != nil {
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
	b, err := text16.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if err = text16.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func same(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := text16.MarshalIndent(got, "", "  ")
		w, _ := text16.MarshalIndent(want, "", "  ")
		t.Fatalf("Go/TS mismatch\ngot: %s\nwant: %s", g, w)
	}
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

func reads() []record {
	ops := []record{{"op": "counts"}, {"op": "seqs", "id": "s1"}, {"op": "seqs", "id": "missing"},
		{"op": "latest", "agent": "codex"}, {"op": "latest", "agent": "codex", "project": "p1"}, {"op": "latest", "agent": "missing"},
		{"op": "get", "id": "e-turn"}, {"op": "get", "id": "missing"}}
	for _, options := range []record{
		{}, {"query": "neb"}, {"query": "bula"}, {"query": "中文检索"}, {"query": "한국어 カタカナ"}, {"query": "!!! a I"},
		{"query": "NEBULA nebula", "limit": 2.9}, {"limit": 0}, {"limit": -7}, {"limit": 999999999999.0},
		{"project": "p1", "sessionId": "s1", "role": "assistant", "kinds": []string{"note"}, "refs": []string{" src/a.ts "}},
		{"refs": []string{"src/a"}}, {"refs": []string{" ", "\ufeffbom\ufeff"}}, {"project": "absent", "query": "nebula"},
		{"statuses": []string{"blocked"}, "query": "检索"}, {"query": "network"}, {"query": "bula absent"},
	} {
		ops = append(ops, record{"op": "events", "options": options}, record{"op": "checkpoints", "options": options})
	}
	return ops
}

func TestTypeScriptDifferentialAndCrossRead(t *testing.T) {
	jsPath, goPath := filepath.Join(t.TempDir(), "js.sqlite"), filepath.Join(t.TempDir(), "go.sqlite")
	write, read := fixture(), reads()
	same(t, native(t, goPath, write), node(t, jsPath, write))
	want := node(t, jsPath, read)
	same(t, native(t, goPath, read), want)
	same(t, native(t, jsPath, read), want)
	same(t, node(t, goPath, read), want)
	// Assert real weighted FTS ranking, including relevance overriding recency.
	ranks := node(t, jsPath, []record{{"op": "events", "options": record{"query": "nebula"}}})
	ids := []string{}
	for _, row := range ranks[0].([]any) {
		ids = append(ids, row.(map[string]any)["eventId"].(string))
	}
	same(t, ids, []string{"e-kind", "e-ref", "e-text"})
	ranks = node(t, jsPath, []record{{"op": "checkpoints", "options": record{"query": "nebula"}}})
	ids = []string{}
	for _, row := range ranks[0].([]any) {
		ids = append(ids, row.(map[string]any)["checkpointId"].(string))
	}
	same(t, ids, []string{"c-status", "c-summary"})
	updated := event("e-text", 90, 900, "updated", "replacement only", []string{"changed"})
	updated["sessionId"] = "must-not-replace-original"
	changedCP := checkpoint("c-summary", 90, 900, "updated", "replacement checkpoint")
	changedCP["sessionId"] = "must-not-replace-original"
	updateSession := record{"sessionId": "s1", "agent": "codex", "project": "p1", "goal": "changed", "tags": []string{}, "createdAt": "must-not-replace-original", "updatedAt": "2026-12-01"}
	updates := []record{{"op": "event", "row": updated}, {"op": "checkpoint", "row": changedCP}, {"op": "session", "row": updateSession}}
	same(t, native(t, goPath, updates), node(t, jsPath, updates))
	same(t, native(t, goPath, read), node(t, jsPath, read))
}
