package sqlite_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cache "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestUnicodeSearchAndFilterDifferential(t *testing.T) {
	jsPath, goPath := filepath.Join(t.TempDir(), "js.sqlite"), filepath.Join(t.TempDir(), "go.sqlite")
	texts := []string{"ος", "οσa", "i\u0307stanbul", "𠀀𠀁𠀂𠀃𠀄", "ひらがな カタカナ 한글검색", "abc中def文", "ΟΣΟΣ", "aσ\u0301b"}
	ops := []record{}
	for i, text := range texts {
		ops = append(ops, record{"op": "event", "row": event(text, i+1, i+1, "note", text, []string{"\u0085ref\u0085", "\u00a0ref\u00a0"})})
	}
	same(t, native(t, goPath, ops), node(t, jsPath, ops))
	queries := []record{}
	for _, query := range []string{"ΟΣ", "ΟΣa", "İSTANBUL", "𠀀𠀁𠀂𠀃𠀄", "ひらがな", "カタカナ", "한글검색", "abc中def文", "中", "中abc", "ΟΣΟΣ", "AΣ\u0301B"} {
		queries = append(queries, record{"op": "events", "options": record{"query": query}})
	}
	for _, ref := range []string{"\u0085ref\u0085", "ref", "\u00a0ref\u00a0", "\ufeffref\ufeff"} {
		queries = append(queries, record{"op": "events", "options": record{"refs": []string{ref}}})
	}
	same(t, native(t, goPath, queries), node(t, jsPath, queries))
	// Exercise Unicode lowercasing through LIKE as well as FTS's own folding.
	mutation := []record{{"op": "sql", "sql": "DROP TABLE events_fts; CREATE TABLE events_fts (event_id, kind, text, refs);"}}
	node(t, jsPath, mutation)
	node(t, goPath, mutation)
	same(t, native(t, goPath, queries), node(t, jsPath, queries))
}

func TestJSONSearchUsesJSONStringifyEscaping(t *testing.T) {
	jsPath, goPath := filepath.Join(t.TempDir(), "js.sqlite"), filepath.Join(t.TempDir(), "go.sqlite")
	cp := checkpoint("json", 1, 1, "done", "plain")
	cp["nextActions"] = []string{"<alpha>&", "\u2028", "\u2029"}
	cp["artifacts"] = []string{"<artifact>"}
	literal := checkpoint("literal", 2, 2, "literal", "plain")
	literal["nextActions"] = []string{`\u2028`, `\u2029`}
	write := []record{{"op": "checkpoint", "row": cp}, {"op": "checkpoint", "row": literal}}
	same(t, native(t, goPath, write), node(t, jsPath, write))
	read := []record{}
	for _, query := range []string{"u003c", "u003e", "u0026", "u2028", "u2029", "alpha", "artifact"} {
		for _, status := range []string{"done", "literal"} {
			read = append(read, record{"op": "checkpoints", "options": record{"query": query, "statuses": []string{status}}})
		}
	}
	same(t, native(t, goPath, read), node(t, jsPath, read))
	// Backfill indexes JSON source rather than the joined-array upsert document.
	mutation := []record{{"op": "sql", "sql": "DELETE FROM checkpoints_fts;"}}
	node(t, jsPath, mutation)
	node(t, goPath, mutation)
	same(t, native(t, goPath, read), node(t, jsPath, read))
}

// Keep the request and response as raw JSON: encoding/json.Unmarshal would
// replace the isolated surrogate before it ever reached the Node oracle.
func TestNodeSQLiteSurrogateBindingBoundary(t *testing.T) {
	root := oracleRoot(t)
	dbPath := filepath.Join(t.TempDir(), "surrogate.sqlite")
	pathJSON, err := json.Marshal(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	request := `{"path":` + string(pathJSON) + `,"ops":[
 {"op":"event","row":{"eventId":"surrogate","sessionId":"s1","seq":1,"ts":"2026-11-27T00:00:00Z","tsEpoch":1,"project":"p1","agent":"codex","role":"assistant","kind":"note","text":"L\ud800|T\udc00|P\ud83d\ude00|Z\ud800\ud800","refs":["r\ud800","r\udc00","pair\ud83d\ude00"],"turn":{"low":"\udc00","deep":[{"x\ud800":"v\ud800"}],"pair":"\ud83d\ude00"},"textHash":"hash","signatureHash":"signature"}},
 {"op":"inspect","sql":"SELECT text, hex(text) AS text_hex, refs_json, refs_flat, hex(refs_flat) AS flat_hex, turn_json FROM events"},
 {"op":"inspect","sql":"SELECT ref, hex(ref) AS ref_hex FROM event_refs ORDER BY hex(ref)"},
 {"op":"get","id":"surrogate"},
 {"op":"inspect","sql":"SELECT ref, hex(ref) AS ref_hex FROM event_refs ORDER BY hex(ref)"},
 {"op":"events","options":{"refs":["r\ud800"],"limit":20}},
 {"op":"events","options":{"refs":["r\udc00"],"limit":20}}
]}`
	file := filepath.Join(t.TempDir(), "raw-request.json")
	if err = os.WriteFile(file, []byte(request), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join(root, "mcp-server/node_modules/tsx/dist/cli.mjs"), "oracle.mjs", file)
	cmd.Env = append(os.Environ(), "CONTEXTDB_TS_ROOT="+root)
	output, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("Node surrogate probe: %v\n%s", err, exit.Stderr)
		}
		t.Fatal(err)
	}
	var results []json.RawMessage
	if err = json.Unmarshal(output, &results); err != nil {
		t.Fatal(err)
	}
	var raw []map[string]string
	if err = json.Unmarshal(results[1], &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1 {
		t.Fatalf("missing stored event: %s", results[1])
	}
	stored := raw[0]
	if stored["text"] != "L�|T�|P😀|Z��" {
		t.Fatalf("Node scalar conversion: %q", stored["text"])
	}
	if stored["refs_json"] != `["r\ud800","r\udc00","pair😀"]` {
		t.Fatalf("Node refs JSON conversion: %q", stored["refs_json"])
	}
	if stored["turn_json"] != `{"low":"\udc00","deep":[{"x\ud800":"v\ud800"}],"pair":"😀"}` {
		t.Fatalf("Node turn JSON conversion: %q", stored["turn_json"])
	}
	if !strings.Contains(string(results[3]), `"refs":["r\ud800","r\udc00","pair😀"]`) ||
		!strings.Contains(string(results[3]), `"turn":{"low":"\udc00","deep":[{"x\ud800":"v\ud800"}],"pair":"😀"}`) {
		t.Fatalf("Node public read lost surrogate escapes: %s", results[3])
	}
	t.Logf("Node stored TEXT/JSON: %s", results[1])
	t.Logf("Node event_refs immediately after upsert: %s", results[2])
	t.Logf("Node event_refs after read/Ensure JSON1 backfill: %s", results[4])
	refHexes := func(raw json.RawMessage) []string {
		var refs []map[string]string
		if err := json.Unmarshal(raw, &refs); err != nil {
			t.Fatal(err)
		}
		hexes := []string{}
		for _, ref := range refs {
			hexes = append(hexes, ref["ref_hex"])
		}
		return hexes
	}
	same(t, refHexes(results[2]), []string{"70616972F09F9880", "72EFBFBD"})
	same(t, refHexes(results[4]), []string{"70616972F09F9880", "72EDA080", "72EDB080", "72EFBFBD"})
	for _, i := range []int{5, 6} {
		var rows []json.RawMessage
		if err = json.Unmarshal(results[i], &rows); err != nil || len(rows) != 1 {
			t.Fatalf("Node surrogate ref filter: %s (%v)", results[i], err)
		}
	}
	// Decode the oracle's raw JSON losslessly, including object keys. Comparing
	// through encoding/json here would erase the very mismatch under test.
	db, err := cache.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	row, err := db.EventByID(ctx, "surrogate")
	if err != nil {
		t.Fatal(err)
	}
	var want record
	if err = text16.Unmarshal(results[3], &want); err != nil {
		t.Fatal(err)
	}
	same(t, losslessJSON(t, row), want)
	// Feed the actual shared WTF-8 representation to native writes and cross-read
	// it with both adapters. JSON string keys and scalar TEXT have distinct rules.
	high, low := text16.FromUnits([]uint16{0xd800}), text16.FromUnits([]uint16{0xdc00})
	goPath := filepath.Join(t.TempDir(), "go-wtf8.sqlite")
	goDB, err := cache.Open(goPath)
	if err != nil {
		t.Fatal(err)
	}
	defer goDB.Close()
	input := event("surrogate", 1, 1, "note", "L"+high+"|T"+low+"|P😀|Z"+high+high, []string{"r" + high, "r" + low, "pair😀"})
	input["turn"] = record{"low": low, "deep": []any{record{"x" + high: "v" + high}}, "pair": "😀"}
	if err = goDB.UpsertEvent(ctx, input); err != nil {
		t.Fatal(err)
	}
	checkRaw(t, goPath, func(raw rawDB) {
		var textHex, refsJSON, turnJSON string
		if err := raw.QueryRow("SELECT hex(text), refs_json, turn_json FROM events").Scan(&textHex, &refsJSON, &turnJSON); err != nil {
			t.Fatal(err)
		}
		same(t, textHex, stored["text_hex"])
		same(t, refsJSON, stored["refs_json"])
		var gotTurn, wantTurn record
		if err := text16.Unmarshal([]byte(turnJSON), &gotTurn); err != nil {
			t.Fatal(err)
		}
		if err := text16.Unmarshal([]byte(stored["turn_json"]), &wantTurn); err != nil {
			t.Fatal(err)
		}
		same(t, gotTurn, wantTurn)
	})
	goRead := node(t, goPath, []record{{"op": "get", "id": "surrogate"}})
	same(t, goRead, []any{want})
	row, err = goDB.EventByID(ctx, "surrogate")
	if err != nil {
		t.Fatal(err)
	}
	same(t, losslessJSON(t, row), want)
}

func losslessJSON(t *testing.T, value any) any {
	t.Helper()
	data, err := text16.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err = text16.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSurrogateAllColumnsAndFiltersDifferential(t *testing.T) {
	high, low := text16.FromUnits([]uint16{0xd800}), text16.FromUnits([]uint16{0xdc00})
	jsPath, goPath := filepath.Join(t.TempDir(), "js.sqlite"), filepath.Join(t.TempDir(), "go.sqlite")
	session := record{"sessionId": "s" + high, "agent": "a" + high, "project": "p" + high, "goal": "g" + low,
		"tags": []string{high, low, "😀"}, "createdAt": "c" + high, "updatedAt": "u" + low}
	e := event("e"+high, 1, 1, "kind"+low, "searchable text"+high, []string{"r" + high, "r" + low})
	e["sessionId"], e["project"], e["agent"], e["role"] = session["sessionId"], session["project"], session["agent"], "role"+high
	e["ts"], e["textHash"], e["signatureHash"] = "ts"+low, "h"+high, "h"+low
	e["turn"] = record{high: []any{low, record{low: high}}}
	cp := checkpoint("c"+low, 1, 1, "status"+high, "searchable summary"+low)
	cp["sessionId"], cp["project"], cp["agent"], cp["ts"] = session["sessionId"], session["project"], session["agent"], "ts"+high
	cp["nextActions"], cp["artifacts"] = []string{high, low, "alpha<&>\u2028"}, []string{low, high}
	cp["telemetry"] = record{"verification": record{"result": "passed" + high, "unknown": low}, "retryCount": 2,
		"elapsedMs": 12.5, "failureCategory": "failure" + low, "cost": record{high: low, "usd": 0.25}, "unknown": record{low: high}}
	writes := []record{{"op": "session", "row": session}, {"op": "event", "row": e}, {"op": "checkpoint", "row": cp}}
	same(t, native(t, goPath, writes), node(t, jsPath, writes))
	reads := []record{{"op": "get", "id": e["eventId"]}, {"op": "latest", "agent": session["agent"], "project": session["project"]},
		{"op": "seqs", "id": session["sessionId"]}, {"op": "counts"}}
	for _, query := range []string{"", "searchable", "archable", "uD800", high} {
		reads = append(reads,
			record{"op": "events", "options": record{"project": session["project"], "sessionId": session["sessionId"], "role": e["role"], "kinds": []string{"kind" + low}, "refs": []string{"r" + high}, "query": query}},
			record{"op": "checkpoints", "options": record{"project": session["project"], "sessionId": session["sessionId"], "statuses": []string{"status" + high}, "query": query}})
	}
	reads = append(reads, record{"op": "checkpoints"})
	want := node(t, jsPath, reads)
	same(t, native(t, goPath, reads), want)
	same(t, native(t, jsPath, reads), want)
	same(t, node(t, goPath, reads), want)
	// Preserve JSON1's raw ref-key bytes and JSON/telemetry fallback/backfill rules.
	mutation := []record{{"op": "sql", "sql": `DELETE FROM events_fts; DELETE FROM checkpoints_fts; DELETE FROM event_refs;
 UPDATE checkpoints SET telemetry_json = 'broken';`}}
	node(t, jsPath, mutation)
	node(t, goPath, mutation)
	want = node(t, jsPath, reads)
	same(t, native(t, goPath, reads), want)
	same(t, node(t, goPath, reads), want)
	refs := []record{{"op": "inspect", "sql": "SELECT hex(event_id) AS id_hex, hex(ref) AS ref_hex FROM event_refs ORDER BY hex(event_id), hex(ref)"}}
	same(t, node(t, goPath, refs), node(t, jsPath, refs))
}

func TestRawSQLiteTextUTF8DecodingDifferential(t *testing.T) {
	jsPath, goPath := filepath.Join(t.TempDir(), "js.sqlite"), filepath.Join(t.TempDir(), "go.sqlite")
	writes := []record{{"op": "event", "row": event("raw", 1, 1, "note", "initial", []string{})}}
	native(t, goPath, writes)
	node(t, jsPath, writes)
	for _, hex := range []string{"EDA080", "EDB080", "EDA080EDB080", "E282", "E28241", "F09F98", "C080", "F4908080", "EFBBBF", "00", "610062"} {
		mutation := []record{{"op": "sql", "sql": "UPDATE events SET text=CAST(X'" + hex + "' AS TEXT), turn_json=CAST(X'7B2278223A22" + hex + "227D' AS TEXT);"}}
		node(t, jsPath, mutation)
		node(t, goPath, mutation)
		reads := []record{{"op": "get", "id": "raw"}}
		t.Run(hex, func(t *testing.T) { same(t, native(t, goPath, reads), node(t, jsPath, reads)) })
	}
}
