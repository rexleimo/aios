package store_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestCanonicalFilesAndActualTSIndexDifferential(t *testing.T) {
	ctx := context.Background()
	native, js := newFixture(t), newFixture(t)
	create := contextdb.Record{"sessionId": "shared-session", "agent": "codex", "project": "p", "goal": "goal 中文😀", "tags": []string{"test", "native"}}
	meta, err := native.s.CreateSession(ctx, create)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, meta, js.js("create", create))
	for _, f := range []*fixture{native, js} {
		state := mustJSON(t, f.s.SessionPaths("shared-session").State)
		state["extension"] = contextdb.Record{"preserve": true}
		state["lastEventSeq"] = "0"
		writeJSON(t, f.s.SessionPaths("shared-session").State, state)
	}
	event := contextdb.Record{"sessionId": "shared-session", "role": "assistant", "kind": "analysis", "text": "  line1\n\t中文 <tag> 😀\u2028next  ", "refs": []any{"z", " a ", "a", "\U00010000", "\ue000", false}, "turn": contextdb.Record{"turnId": " turn-1 ", "parentTurnId": "parent", "turnType": " MAIN ", "environment": "<local> \u2028 \\u2028", "workItemRefs": []string{"b", "a", "a"}, "nextStateRefs": []string{"next"}, "hindsightStatus": " PENDING ", "outcome": " SUCCESS ", "ignored": "drop"}}
	row, err := native.s.AppendEvent(ctx, event)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, row, js.js("append", event))
	// Exactly 30 seconds still deduplicates normalized text and sorted refs.
	native.advance(30 * time.Second)
	js.advance(30 * time.Second)
	event["text"] = "line1 中文 <tag> 😀 next"
	duplicate, err := native.s.AppendEvent(ctx, event)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, duplicate, row)
	equalJSON(t, duplicate, js.js("append", event))
	native.advance(time.Millisecond)
	js.advance(time.Millisecond)
	row, err = native.s.AppendEvent(ctx, event)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, row, js.js("append", event))
	cp := contextdb.Record{"sessionId": "shared-session", "summary": "Milestone 中文 😀", "status": "blocked", "nextActions": []string{" next ", "next", "", "verify"}, "artifacts": []string{" file.ts ", "file.ts", "other.go"}, "telemetry": contextdb.Record{"verification": contextdb.Record{"result": "partial", "evidence": " go test ", "ignored": 1}, "retryCount": 2.9, "failureCategory": " Network ", "elapsedMs": 123.9, "cost": contextdb.Record{"inputTokens": 10.9, "outputTokens": 3.2, "totalTokens": -1, "usd": 0.125}}}
	checkpoint, err := native.s.WriteCheckpoint(ctx, cp)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, checkpoint, js.js("checkpoint", cp))
	equalJSON(t, native.js("snapshot", contextdb.Record{"sessionId": "shared-session"}), js.js("snapshot", contextdb.Record{"sessionId": "shared-session"}))
	latest, err := native.s.FindLatestSession(ctx, "codex", "p")
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, latest, js.js("latest", contextdb.Record{"agent": "codex", "project": "p"}))
	counts, err := native.s.Index.Counts(ctx)
	if err != nil || counts.Events != 2 || counts.Checkpoints != 1 || counts.Sessions != 1 {
		t.Fatal(counts, err)
	}
	if _, err = native.s.CreateSession(ctx, create); !os.IsExist(err) {
		t.Fatal("duplicate session accepted", err)
	}
}

func TestTSWriteGoReadGoWriteTSRead(t *testing.T) {
	f := newFixture(t)
	f.js("create", contextdb.Record{"sessionId": "cross", "agent": "a", "project": "p", "goal": "g"})
	want := f.js("append", contextdb.Record{"sessionId": "cross", "role": "user", "text": "JS entry"})
	rows, err := f.s.ReadSessionEvents(context.Background(), "cross")
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, rows, []any{want})
	got, err := f.s.AppendEvent(context.Background(), contextdb.Record{"sessionId": "cross", "role": "assistant", "text": "Go entry", "turn": contextdb.Record{"turnId": "go"}})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := record(f.js("snapshot", contextdb.Record{"sessionId": "cross"}))
	equalJSON(t, snapshot["events"], []any{want, got})
	counts, err := f.s.Index.Counts(context.Background())
	if err != nil || counts.Events != 2 {
		t.Fatal(counts, err)
	}
}

func TestMalformedInteriorToleranceAndStrictLastLine(t *testing.T) {
	f := newFixture(t)
	f.create(t, "malformed")
	paths := f.s.SessionPaths("malformed")
	write(t, paths.Events, "{broken\n{\"seq\":1,\"role\":\"user\",\"kind\":\"message\",\"text\":\"kept\",\"ts\":\"2026-11-27T08:00:00.000Z\",\"refs\":[]}\n")
	rows, err := f.s.ReadSessionEvents(context.Background(), "malformed")
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	state := mustJSON(t, paths.State)
	state["lastEventSeq"] = 1
	writeJSON(t, paths.State, state)
	if _, err = f.s.AppendEvent(context.Background(), contextdb.Record{"sessionId": "malformed", "role": "assistant", "text": "new"}); err != nil {
		t.Fatal(err)
	}
	write(t, paths.Events, read(t, paths.Events)+"{broken-tail\n")
	before := read(t, paths.Events)
	_, err = f.s.AppendEvent(context.Background(), contextdb.Record{"sessionId": "malformed", "role": "user", "text": "must fail"})
	if err == nil {
		t.Fatal("invalid last line accepted")
	}
	if read(t, paths.Events) != before {
		t.Fatal("bad last line was modified")
	}
	if _, err = os.Stat(filepath.Join(paths.Dir, ".session.lock")); !os.IsNotExist(err) {
		t.Fatal("lock leaked", err)
	}
}

func TestTelemetryOptionalAndStateUnknownFields(t *testing.T) {
	native, js := newFixture(t), newFixture(t)
	native.create(t, "optional")
	js.js("create", contextdb.Record{"sessionId": "optional", "agent": "codex", "project": "p", "goal": "goal", "tags": []string{"test"}})
	for _, f := range []*fixture{native, js} {
		state := mustJSON(t, f.s.SessionPaths("optional").State)
		state["custom"] = []any{1, "kept"}
		state["lastCheckpointSeq"] = "4"
		writeJSON(t, f.s.SessionPaths("optional").State, state)
	}
	input := contextdb.Record{"sessionId": "optional", "summary": "optional", "telemetry": contextdb.Record{"verification": contextdb.Record{"result": "PASSED"}, "retryCount": "2", "elapsedMs": -1, "cost": contextdb.Record{"usd": "0.1"}}}
	row, err := native.s.WriteCheckpoint(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := row["telemetry"]; exists {
		t.Fatal("invalid telemetry retained", row)
	}
	equalJSON(t, row, js.js("checkpoint", input))
	equalJSON(t, native.js("snapshot", contextdb.Record{"sessionId": "optional"}), js.js("snapshot", contextdb.Record{"sessionId": "optional"}))
	input["telemetry"] = contextdb.Record{"cost": contextdb.Record{"usd": 1e-7}}
	input["nextActions"] = []string(nil)
	input["artifacts"] = []string(nil)
	row, err = native.s.WriteCheckpoint(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, row, js.js("checkpoint", input))
	equalJSON(t, native.js("snapshot", contextdb.Record{"sessionId": "optional"}), js.js("snapshot", contextdb.Record{"sessionId": "optional"}))
	if _, err := store.ReadJSONL(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Fatal(err)
	}
}

func surrogateInputs() (contextdb.Record, contextdb.Record, contextdb.Record) {
	high, low := string([]byte{0xed, 0xa0, 0x80}), string([]byte{0xed, 0xbf, 0xbf})
	create := contextdb.Record{"sessionId": "surrogate", "agent": "a", "project": "p", "goal": "goal " + high, "tags": []string{"tag" + low}}
	event := contextdb.Record{"sessionId": "surrogate", "role": "user", "text": "Text " + high + " | " + low + " | 😀 sep\u2028", "refs": []string{"z", high, low, "\ufffd", "😀"}, "turn": contextdb.Record{"turnId": "turn" + low, "environment": "env" + high, "workItemRefs": []string{low, high}}}
	checkpoint := contextdb.Record{"sessionId": "surrogate", "summary": "summary" + high, "nextActions": []string{" next" + low + " "}, "artifacts": []string{"file" + high}, "telemetry": contextdb.Record{"failureCategory": "MiXeD" + high + "END"}}
	return create, event, checkpoint
}

func TestLoneSurrogateCanonicalJSONAndUTF16UnitsDifferential(t *testing.T) {
	native, js := newFixture(t), newFixture(t)
	create, event, checkpoint := surrogateInputs()
	ctx := context.Background()
	if _, err := native.s.CreateSession(ctx, create); err != nil {
		t.Fatal(err)
	}
	if _, err := native.s.AppendEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	if _, err := native.s.WriteCheckpoint(ctx, checkpoint); err != nil {
		t.Fatal(err)
	}
	js.js("surrogateFixture", contextdb.Record{})
	// Compare original escaped JSON and independently computed UTF-16 units.
	// Never decode both strings with encoding/json before checking equality.
	if raw := read(t, native.s.SessionPaths("surrogate").Events); !strings.Contains(strings.ToLower(raw), `\ud800`) || !strings.Contains(strings.ToLower(raw), `\udfff`) {
		t.Fatalf("canonical JSON lost lone UTF-16 units: %q", raw)
	}
	options := contextdb.Record{"sessionId": "surrogate", "units": true, "canonicalOnly": true}
	equalJSON(t, native.js("snapshot", options), js.js("snapshot", options))
	if raw := read(t, native.s.SessionPaths("surrogate").Summary); !utf8.ValidString(raw) || !strings.Contains(raw, "summary\ufffd") {
		t.Fatalf("plain Markdown must use Node UTF-8 replacement semantics: %q", raw)
	}
}

func TestLoneSurrogateJSWriteGoReadAndNodeUTF8Hashes(t *testing.T) {
	f := newFixture(t)
	f.js("surrogateFixture", contextdb.Record{})
	_, want, _ := surrogateInputs()
	rows, err := f.s.ReadSessionEvents(context.Background(), "surrogate")
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if rows[0]["text"] != want["text"] {
		t.Fatalf("Go reader lost original UTF-16 units: got bytes %x want %x", rows[0]["text"], want["text"])
	}
	native := newFixture(t)
	create, event, _ := surrogateInputs()
	if _, err = native.s.CreateSession(context.Background(), create); err != nil {
		t.Fatal(err)
	}
	if _, err = native.s.AppendEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	actual, err := store.ReadJSONL(filepath.Join(native.s.Root, "index", "events.jsonl"))
	if err != nil || len(actual) != 1 {
		t.Fatal(actual, err)
	}
	expected, err := store.ReadJSONL(filepath.Join(f.s.Root, "index", "events.jsonl"))
	if err != nil || len(expected) != 1 {
		t.Fatal(expected, err)
	}
	for _, key := range []string{"textHash", "signatureHash"} {
		if actual[0][key] != expected[0][key] {
			t.Fatalf("%s differs from Node Buffer UTF-8 hash: %v vs %v", key, actual[0][key], expected[0][key])
		}
	}
}

func TestCanonicalRawUTF8DecodeRetainsJSONEscapesAndUnknownState(t *testing.T) {
	f := nativeFixture(t)
	f.create(t, "raw")
	paths := f.s.SessionPaths("raw")
	high, low := string([]byte{0xed, 0xa0, 0x80}), string([]byte{0xed, 0xbf, 0xbf})
	cases := []struct {
		name        string
		raw         []byte
		replacement string
	}{{"surrogate bytes", []byte{0xed, 0xa0, 0x80}, "\ufffd\ufffd\ufffd"}, {"short three byte prefix", []byte{0xe2, 0x82}, "\ufffd"}, {"short four byte prefix", []byte{0xf0, 0x90, 0x80}, "\ufffd"}, {"bad continuation", []byte{0xe2, 0x28, 0xa1}, "\ufffd(\ufffd"}}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			raw := append([]byte(`{"seq":1,"ts":"2026-11-27T08:00:00.000Z","role":"user","kind":"message","text":"raw `), item.raw...)
			raw = append(raw, []byte(` / \ud800","refs":[]}`+"\n")...)
			write(t, paths.Events, string(raw))
			rows, err := f.s.ReadSessionEvents(context.Background(), "raw")
			if err != nil || len(rows) != 1 {
				t.Fatal(rows, err)
			}
			want := "raw " + item.replacement + " / " + high
			if rows[0]["text"] != want {
				t.Fatalf("raw decoding changed JSON escape or wrong replacement: got %x want %x", rows[0]["text"], want)
			}
			snapshot := record(f.js("snapshot", contextdb.Record{"sessionId": "raw", "units": true, "canonicalOnly": true}))
			oracleRows := snapshot["events"].([]any)
			expectedUnits := record(oracleRows[0])["text"]
			equalJSON(t, text16.Units(rows[0]["text"].(string)), expectedUnits)
		})
	}
	state := mustJSON(t, paths.State)
	state["custom"+high] = contextdb.Record{"nested": []string{high, low}}
	writeJSON(t, paths.State, state)
	if _, err := f.s.WriteCheckpoint(context.Background(), contextdb.Record{"sessionId": "raw", "summary": "state retained"}); err != nil {
		t.Fatal(err)
	}
	state = mustJSON(t, paths.State)
	equalJSON(t, state["custom"+high], contextdb.Record{"nested": []string{high, low}})
}

func TestCheckpointUnicodeCaseAndJSONNumberInputsMatchTS(t *testing.T) {
	native, js := newFixture(t), newFixture(t)
	native.create(t, "case")
	js.js("create", contextdb.Record{"sessionId": "case", "agent": "codex", "project": "p", "goal": "goal", "tags": []string{"test"}})
	input, err := text16.Decode([]byte(`{"sessionId":"case","summary":"unicode","telemetry":{"failureCategory":"ΟΣ İ \ud800 END","retryCount":2.9,"elapsedMs":1e2,"cost":{"inputTokens":4.9,"outputTokens":2.1,"usd":1e-7}}}`))
	if err != nil {
		t.Fatal(err)
	}
	row, err := native.s.WriteCheckpoint(context.Background(), record(input))
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, row, js.js("checkpoint", record(input)))
	want := "ος i\u0307 " + string([]byte{0xed, 0xa0, 0x80}) + " end"
	if got := record(row["telemetry"])["failureCategory"]; got != want {
		t.Fatalf("wrong case or lost unit: got %x want %x", got, want)
	}
	options := contextdb.Record{"sessionId": "case", "units": true, "canonicalOnly": true}
	equalJSON(t, native.js("snapshot", options), js.js("snapshot", options))
}
