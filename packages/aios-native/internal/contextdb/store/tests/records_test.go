package store_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestCanonicalFilesAndSQLitePersistence(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	create := contextdb.Record{"sessionId": "shared-session", "agent": "codex", "project": "p", "goal": "goal 中文😀", "tags": []string{"test", "native"}}
	meta, err := f.s.CreateSession(ctx, create)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, meta, contextdb.Record{
		"schemaVersion": 1, "sessionId": "shared-session", "agent": "codex", "project": "p", "goal": "goal 中文😀",
		"tags": []string{"test", "native"}, "status": "running", "createdAt": "2026-11-27T08:00:00.000Z", "updatedAt": "2026-11-27T08:00:00.000Z",
	})

	paths := f.s.SessionPaths("shared-session")
	state := mustJSON(t, paths.State)
	state["extension"] = contextdb.Record{"preserve": true}
	state["lastEventSeq"] = "0"
	writeJSON(t, paths.State, state)

	event := contextdb.Record{
		"sessionId": "shared-session", "role": "assistant", "kind": "analysis",
		"text": "  line1\n\t中文 <tag> 😀\u2028next  ",
		"refs": []any{"z", " a ", "a", "\U00010000", "\ue000", false},
		"turn": contextdb.Record{
			"turnId": " turn-1 ", "parentTurnId": "parent", "turnType": " MAIN ", "environment": "<local> \u2028 \\u2028",
			"workItemRefs": []string{"b", "a", "a"}, "nextStateRefs": []string{"next"}, "hindsightStatus": " PENDING ", "outcome": " SUCCESS ", "ignored": "drop",
		},
	}
	row, err := f.s.AppendEvent(ctx, event)
	if err != nil {
		t.Fatal(err)
	}
	wantTurn := contextdb.Record{
		"turnId": "turn-1", "parentTurnId": "parent", "turnType": "main", "environment": "<local> \u2028 \\u2028",
		"workItemRefs": []string{"a", "b"}, "nextStateRefs": []string{"next"}, "hindsightStatus": "pending", "outcome": "success",
	}
	equalJSON(t, row, contextdb.Record{
		"seq": 1, "ts": "2026-11-27T08:00:00.000Z", "role": "assistant", "kind": "analysis",
		"text": "  line1\n\t中文 <tag> 😀\u2028next  ", "refs": []string{"a", "z", "\U00010000", "\ue000"}, "turn": wantTurn,
	})

	// Exactly 30 seconds still deduplicates normalized text and sorted refs.
	f.advance(30 * time.Second)
	event["text"] = "line1 中文 <tag> 😀 next"
	duplicate, err := f.s.AppendEvent(ctx, event)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, duplicate, row)

	// One millisecond past the 30-second window appends a new sequence.
	f.advance(time.Millisecond)
	row2, err := f.s.AppendEvent(ctx, event)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, row2, contextdb.Record{
		"seq": 2, "ts": "2026-11-27T08:00:30.001Z", "role": "assistant", "kind": "analysis",
		"text": "line1 中文 <tag> 😀 next", "refs": []string{"a", "z", "\U00010000", "\ue000"}, "turn": wantTurn,
	})

	cp := contextdb.Record{
		"sessionId": "shared-session", "summary": "Milestone 中文 😀", "status": "blocked",
		"nextActions": []string{" next ", "next", "", "verify"}, "artifacts": []string{" file.ts ", "file.ts", "other.go"},
		"telemetry": contextdb.Record{
			"verification": contextdb.Record{"result": "partial", "evidence": " go test ", "ignored": 1},
			"retryCount":   2.9, "failureCategory": " Network ", "elapsedMs": 123.9,
			"cost": contextdb.Record{"inputTokens": 10.9, "outputTokens": 3.2, "totalTokens": -1, "usd": 0.125},
		},
	}
	checkpoint, err := f.s.WriteCheckpoint(ctx, cp)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, checkpoint, contextdb.Record{
		"seq": 1, "ts": "2026-11-27T08:00:30.001Z", "status": "blocked", "summary": "Milestone 中文 😀",
		"nextActions": []string{" next ", "next", "", "verify"}, "artifacts": []string{" file.ts ", "file.ts", "other.go"},
		"telemetry": contextdb.Record{
			"verification": contextdb.Record{"result": "partial", "evidence": "go test"},
			"retryCount":   2, "failureCategory": "network", "elapsedMs": 123,
			"cost": contextdb.Record{"inputTokens": 10, "outputTokens": 3, "totalTokens": 13, "usd": 0.125},
		},
	})

	// Verify persisted canonical files: manifest, meta, state, continuity, summaries, and JSONL logs.
	manifest := mustJSON(t, filepath.Join(f.s.Root, "manifest.json"))
	if manifest["version"] != float64(1) || manifest["layout"] != "l0-l1-l2" {
		t.Fatalf("unexpected manifest: %#v", manifest)
	}
	persistedMeta := mustJSON(t, paths.Meta)
	if persistedMeta["status"] != "blocked" || persistedMeta["updatedAt"] != "2026-11-27T08:00:30.001Z" {
		t.Fatalf("unexpected meta: %#v", persistedMeta)
	}
	equalJSON(t, mustJSON(t, paths.State), contextdb.Record{
		"sessionId": "shared-session", "lastEventAt": "2026-11-27T08:00:30.001Z", "lastEventSeq": 2,
		"lastCheckpointAt": "2026-11-27T08:00:30.001Z", "lastCheckpointSeq": 1, "status": "blocked",
		"nextActions": []string{" next ", "next", "", "verify"}, "extension": contextdb.Record{"preserve": true},
	})
	equalJSON(t, mustJSON(t, paths.ContinuityJSON), contextdb.Record{
		"schemaVersion": 1, "sessionId": "shared-session", "intent": "goal 中文😀", "summary": "Milestone 中文 😀",
		"touchedFiles": []string{"file.ts", "other.go"}, "nextActions": []string{"next", "verify"}, "updatedAt": "2026-11-27T08:00:30.001Z",
	})
	summaryMD := read(t, paths.Summary)
	for _, want := range []string{
		"# Session shared-session", "- Status: blocked", "Milestone 中文 😀",
		"- Verification: partial (go test)", "- Retry Count: 2", "- Failure Category: network",
		"- Elapsed: 123 ms", "- Cost: inputTokens=10 outputTokens=3 totalTokens=13 usd=0.125",
	} {
		if !strings.Contains(summaryMD, want) {
			t.Fatalf("summary markdown missing %q:\n%s", want, summaryMD)
		}
	}
	continuityMD := read(t, paths.ContinuitySummary)
	for _, want := range []string{"# Continuity Summary", "- Session: shared-session", "- file.ts", "- other.go", "- next", "- verify"} {
		if !strings.Contains(continuityMD, want) {
			t.Fatalf("continuity markdown missing %q:\n%s", want, continuityMD)
		}
	}
	if events := mustJSONL(t, paths.Events); len(events) != 2 {
		t.Fatalf("expected 2 events in l2-events.jsonl, got %d", len(events))
	}
	if cps := mustJSONL(t, paths.Checkpoints); len(cps) != 1 {
		t.Fatalf("expected 1 checkpoint in l1-checkpoints.jsonl, got %d", len(cps))
	}
	idxEvents := mustJSONL(t, filepath.Join(f.s.Root, "index", "events.jsonl"))
	if len(idxEvents) != 2 || idxEvents[0]["eventId"] != "shared-session#1" || idxEvents[1]["eventId"] != "shared-session#2" {
		t.Fatalf("unexpected index/events.jsonl: %#v", idxEvents)
	}
	if idxEvents[0]["textHash"] != idxEvents[1]["textHash"] || idxEvents[0]["signatureHash"] != idxEvents[1]["signatureHash"] {
		t.Fatalf("normalized equivalent events should share hashes: %#v vs %#v", idxEvents[0], idxEvents[1])
	}
	idxCheckpoints := mustJSONL(t, filepath.Join(f.s.Root, "index", "checkpoints.jsonl"))
	if len(idxCheckpoints) != 1 || idxCheckpoints[0]["checkpointId"] != "shared-session#C1" {
		t.Fatalf("unexpected index/checkpoints.jsonl: %#v", idxCheckpoints)
	}

	latest, err := f.s.FindLatestSession(ctx, "codex", "p")
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, latest, persistedMeta)

	counts, err := f.s.Index.Counts(ctx)
	if err != nil || counts.Events != 2 || counts.Checkpoints != 1 || counts.Sessions != 1 {
		t.Fatal(counts, err)
	}
	if _, err = f.s.CreateSession(ctx, create); !os.IsExist(err) {
		t.Fatal("duplicate session accepted", err)
	}
	if _, err = f.s.CreateSession(ctx, contextdb.Record{"agent": "codex"}); err == nil {
		t.Fatal("missing project/goal accepted")
	}
	if _, err = f.s.AppendEvent(ctx, contextdb.Record{"sessionId": "shared-session", "role": "user"}); err == nil {
		t.Fatal("missing text accepted")
	}
	if _, err = f.s.WriteCheckpoint(ctx, contextdb.Record{"sessionId": "shared-session"}); err == nil {
		t.Fatal("missing summary accepted")
	}
}

func TestCrossStoreInstanceWriteAndRead(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.s.CreateSession(ctx, contextdb.Record{"sessionId": "cross", "agent": "a", "project": "p", "goal": "g"}); err != nil {
		t.Fatal(err)
	}
	first, err := f.s.AppendEvent(ctx, contextdb.Record{"sessionId": "cross", "role": "user", "text": "first entry"})
	if err != nil {
		t.Fatal(err)
	}
	peer, err := store.Open(store.Config{
		Workspace: f.s.WorkspaceRoot, Env: map[string]string{"AIOS_HOME": f.s.LookupEnv("AIOS_HOME"), "AIOS_NO_WORKSPACE_REGISTRY": "1"},
		Now: f.s.Now, LockTimeout: time.Second, IndexFactory: func(path string) (contextdb.Index, error) { return sqlite.Open(path) },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := peer.Close(); err != nil {
			t.Error(err)
		}
	})
	rows, err := peer.ReadSessionEvents(ctx, "cross")
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, rows, []any{first})
	second, err := peer.AppendEvent(ctx, contextdb.Record{"sessionId": "cross", "role": "assistant", "text": "second entry", "turn": contextdb.Record{"turnId": "go"}})
	if err != nil {
		t.Fatal(err)
	}
	allRows, err := f.s.ReadSessionEvents(ctx, "cross")
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, allRows, []any{first, second})
	counts, err := f.s.Index.Counts(ctx)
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
	ctx := context.Background()
	f := newFixture(t)
	f.create(t, "optional")
	paths := f.s.SessionPaths("optional")
	state := mustJSON(t, paths.State)
	state["custom"] = []any{1, "kept"}
	state["lastCheckpointSeq"] = "4"
	writeJSON(t, paths.State, state)

	input := contextdb.Record{
		"sessionId": "optional", "summary": "optional",
		"telemetry": contextdb.Record{"verification": contextdb.Record{"result": "PASSED"}, "retryCount": "2", "elapsedMs": -1, "cost": contextdb.Record{"usd": "0.1"}},
	}
	row, err := f.s.WriteCheckpoint(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := row["telemetry"]; exists {
		t.Fatal("invalid telemetry retained", row)
	}
	if row["seq"] != float64(5) {
		t.Fatalf("expected seq 5 from string lastCheckpointSeq, got %v", row["seq"])
	}
	persistedState := mustJSON(t, paths.State)
	equalJSON(t, persistedState["custom"], []any{1, "kept"})
	if persistedState["lastCheckpointSeq"] != float64(5) {
		t.Fatalf("unexpected lastCheckpointSeq: %v", persistedState["lastCheckpointSeq"])
	}

	input["telemetry"] = contextdb.Record{"cost": contextdb.Record{"usd": 1e-7}}
	input["nextActions"] = []string(nil)
	input["artifacts"] = []string(nil)
	row, err = f.s.WriteCheckpoint(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, row, contextdb.Record{
		"seq": 6, "ts": "2026-11-27T08:00:00.000Z", "status": "running", "summary": "optional",
		"nextActions": []string{}, "artifacts": []string{}, "telemetry": contextdb.Record{"cost": contextdb.Record{"usd": 1e-7}},
	})
	missing, err := store.ReadJSONL(filepath.Join(t.TempDir(), "missing"))
	if err != nil || len(missing) != 0 {
		t.Fatal(missing, err)
	}
}

func TestCanonicalRawUTF8DecodeAndUnknownState(t *testing.T) {
	f := newFixture(t)
	f.create(t, "raw")
	paths := f.s.SessionPaths("raw")
	cases := []struct {
		name        string
		raw         []byte
		replacement string
	}{
		{"short three byte prefix", []byte{0xe2, 0x82}, "\ufffd"},
		{"short four byte prefix", []byte{0xf0, 0x90, 0x80}, "\ufffd"},
		{"bad continuation", []byte{0xe2, 0x28, 0xa1}, "\ufffd(\ufffd"},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			raw := append([]byte(`{"seq":1,"ts":"2026-11-27T08:00:00.000Z","role":"user","kind":"message","text":"raw `), item.raw...)
			raw = append(raw, []byte(` end","refs":[]}`+"\n")...)
			write(t, paths.Events, string(raw))
			rows, err := f.s.ReadSessionEvents(context.Background(), "raw")
			if err != nil || len(rows) != 1 {
				t.Fatal(rows, err)
			}
			want := "raw " + item.replacement + " end"
			if rows[0]["text"] != want {
				t.Fatalf("wrong replacement: got %q want %q", rows[0]["text"], want)
			}
		})
	}
	state := mustJSON(t, paths.State)
	state["custom"] = contextdb.Record{"nested": []string{"alpha", "beta"}}
	writeJSON(t, paths.State, state)
	if _, err := f.s.WriteCheckpoint(context.Background(), contextdb.Record{"sessionId": "raw", "summary": "state retained"}); err != nil {
		t.Fatal(err)
	}
	state = mustJSON(t, paths.State)
	equalJSON(t, state["custom"], contextdb.Record{"nested": []string{"alpha", "beta"}})
}

func TestCheckpointUnicodeCaseAndJSONNumberInputs(t *testing.T) {
	f := newFixture(t)
	f.create(t, "case")
	input, err := text16.Decode([]byte(`{"sessionId":"case","summary":"unicode","telemetry":{"failureCategory":"ΟΣ İ END","retryCount":2.9,"elapsedMs":1e2,"cost":{"inputTokens":4.9,"outputTokens":2.1,"usd":1e-7}}}`))
	if err != nil {
		t.Fatal(err)
	}
	row, err := f.s.WriteCheckpoint(context.Background(), record(input))
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, row["telemetry"], contextdb.Record{
		"failureCategory": "ος i\u0307 end", "retryCount": 2, "elapsedMs": 100,
		"cost": contextdb.Record{"inputTokens": 4, "outputTokens": 2, "totalTokens": 6, "usd": 1e-7},
	})
}
