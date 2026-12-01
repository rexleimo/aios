package store_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
)

func syncComparable(value any) contextdb.Record {
	row := record(value)
	out := contextdb.Record{}
	for k, v := range row {
		if k != "workspaceRoot" && k != "dbPath" {
			out[k] = v
		}
	}
	return out
}

func TestIncrementalAndRebuildSQLite(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.s.CreateSession(ctx, contextdb.Record{
		"sessionId": "legacy",
		"agent":     "a",
		"project":   "p",
		"goal":      "g",
	}); err != nil {
		t.Fatal(err)
	}
	paths := f.s.SessionPaths("legacy")
	if err := os.Remove(paths.State); err != nil {
		t.Fatal(err)
	}
	write(t, paths.Events, "{bad\n{\"role\":\"user\",\"kind\":\"legacy\",\"text\":\"row one\",\"refs\":\" b \",\"turn\":{\"turnId\":\"x\"}}\n{\"seq\":4.9,\"ts\":\"2024-01-01T00:00:00.000Z\",\"role\":\"assistant\",\"kind\":\"answer\",\"text\":\"row four\",\"refs\":[\"z\",\"a\"]}\n")
	write(t, paths.Checkpoints, "{bad\n{\"status\":\"done\",\"summary\":\"legacy checkpoint\",\"telemetry\":{\"cost\":{\"inputTokens\":3,\"outputTokens\":2}}}\n")

	got, err := f.s.SyncIndex(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), contextdb.Record{
		"ok":                  true,
		"mode":                "incremental",
		"forced":              true,
		"skippedByThrottle":   false,
		"scannedSessions":     1,
		"upsertedSessions":    1,
		"scannedEvents":       2,
		"upsertedEvents":      2,
		"scannedCheckpoints":  1,
		"upsertedCheckpoints": 1,
		"tookMs":              0,
		"syncedAt":            "2026-11-27T08:00:00.000Z",
	})

	ev1, err := f.s.Index.EventByID(ctx, "legacy#1")
	if err != nil || ev1 == nil {
		t.Fatal(ev1, err)
	}
	if ev1["seq"] != float64(1) || ev1["role"] != "user" || ev1["kind"] != "legacy" || ev1["text"] != "row one" || ev1["ts"] != "2026-11-27T08:00:00.000Z" {
		t.Fatalf("unexpected legacy#1: %#v", ev1)
	}
	equalJSON(t, ev1["refs"], []string{"b"})
	equalJSON(t, ev1["turn"], contextdb.Record{"turnId": "x"})

	ev4, err := f.s.Index.EventByID(ctx, "legacy#4")
	if err != nil || ev4 == nil {
		t.Fatal(ev4, err)
	}
	if ev4["seq"] != float64(4) || ev4["role"] != "assistant" || ev4["kind"] != "answer" || ev4["text"] != "row four" || ev4["ts"] != "2024-01-01T00:00:00.000Z" {
		t.Fatalf("unexpected legacy#4: %#v", ev4)
	}
	equalJSON(t, ev4["refs"], []string{"a", "z"})

	checkpoints, err := f.s.Index.SearchCheckpoints(ctx, contextdb.SearchOptions{SessionID: "legacy", Limit: 10})
	if err != nil || len(checkpoints) != 1 {
		t.Fatal(checkpoints, err)
	}
	if checkpoints[0]["checkpointId"] != "legacy#C1" || checkpoints[0]["status"] != "done" || checkpoints[0]["summary"] != "legacy checkpoint" {
		t.Fatalf("unexpected checkpoint: %#v", checkpoints[0])
	}
	equalJSON(t, checkpoints[0]["telemetry"], contextdb.Record{
		"cost": contextdb.Record{"inputTokens": 3, "outputTokens": 2, "totalTokens": 5},
	})

	seqs, err := f.s.Index.IndexedSeqs(ctx, "legacy")
	if err != nil || seqs.EventSeq != 4 || seqs.CheckpointSeq != 1 {
		t.Fatalf("unexpected indexed seqs: %+v (%v)", seqs, err)
	}

	// Within the 1500ms throttle window, non-forced sync skips scanning.
	got, err = f.s.SyncIndex(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), contextdb.Record{
		"ok":                  true,
		"mode":                "incremental",
		"forced":              false,
		"skippedByThrottle":   true,
		"scannedSessions":     0,
		"upsertedSessions":    0,
		"scannedEvents":       0,
		"upsertedEvents":      0,
		"scannedCheckpoints":  0,
		"upsertedCheckpoints": 0,
		"tookMs":              0,
		"syncedAt":            "2026-11-27T08:00:00.000Z",
	})

	// At 1500ms, non-forced sync runs again without re-upserting already-indexed rows.
	f.advance(1500 * time.Millisecond)
	got, err = f.s.SyncIndex(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), contextdb.Record{
		"ok":                  true,
		"mode":                "incremental",
		"forced":              false,
		"skippedByThrottle":   false,
		"scannedSessions":     1,
		"upsertedSessions":    1,
		"scannedEvents":       2,
		"upsertedEvents":      0,
		"scannedCheckpoints":  1,
		"upsertedCheckpoints": 0,
		"tookMs":              0,
		"syncedAt":            "2026-11-27T08:00:01.500Z",
	})

	got, err = f.s.RebuildIndex(ctx)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), contextdb.Record{
		"ok":          true,
		"sessions":    1,
		"events":      2,
		"checkpoints": 1,
		"tookMs":      0,
	})
	counts, err := f.s.Index.Counts(ctx)
	if err != nil || counts.Events != 2 || counts.Checkpoints != 1 || counts.Sessions != 1 {
		t.Fatal(counts, err)
	}
}

// failureIndex wraps the real native SQLite index to inject cache failure boundaries.
type failureIndex struct {
	contextdb.Index
	failUpserts bool
	failReads   int
	readError   string
	rebuilds    int
}

func (i *failureIndex) UpsertEvent(ctx context.Context, row contextdb.Record) error {
	if i.failUpserts {
		return fmt.Errorf("database synthetic cache write failure")
	}
	return i.Index.UpsertEvent(ctx, row)
}

func (i *failureIndex) UpsertCheckpoint(ctx context.Context, row contextdb.Record) error {
	if i.failUpserts {
		return fmt.Errorf("database synthetic cache write failure")
	}
	return i.Index.UpsertCheckpoint(ctx, row)
}

func (i *failureIndex) Recreate(ctx context.Context) error {
	i.rebuilds++
	return i.Index.Recreate(ctx)
}

func (i *failureIndex) EventByID(ctx context.Context, id string) (contextdb.Record, error) {
	if i.failReads > 0 {
		i.failReads--
		return nil, fmt.Errorf("%s", i.readError)
	}
	return i.Index.EventByID(ctx, id)
}

func TestCacheWriteFailureCanonicalPersistenceAndRecovery(t *testing.T) {
	f := newFixture(t)
	f.create(t, "recover")
	index := &failureIndex{Index: f.s.Index, failUpserts: true}
	f.s.Index = index
	if _, err := f.s.AppendEvent(context.Background(), contextdb.Record{"sessionId": "recover", "role": "user", "text": "canonical event"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.WriteCheckpoint(context.Background(), contextdb.Record{"sessionId": "recover", "summary": "canonical checkpoint"}); err != nil {
		t.Fatal(err)
	}
	counts, err := index.Counts(context.Background())
	if err != nil || counts.Events != 0 || counts.Checkpoints != 0 {
		t.Fatal(counts, err)
	}
	index.failUpserts = false
	if _, err = f.s.SyncIndex(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	counts, err = index.Counts(context.Background())
	if err != nil || counts.Events != 1 || counts.Checkpoints != 1 {
		t.Fatal(counts, err)
	}
	index.failReads = 2
	index.readError = "database is malformed"
	var event contextdb.Record
	err = f.s.WithSidecarRead(context.Background(), func(db contextdb.Index) error {
		var err error
		event, err = db.EventByID(context.Background(), "recover#1")
		return err
	})
	if err != nil || event == nil || index.rebuilds != 1 {
		t.Fatal(event, index.rebuilds, err)
	}
	index.failReads = 1
	index.readError = "reader contract violation"
	before := index.rebuilds
	err = f.s.WithSidecarRead(context.Background(), func(db contextdb.Index) error {
		_, err := db.EventByID(context.Background(), "recover#1")
		return err
	})
	if err == nil || index.rebuilds != before {
		t.Fatal("unrecoverable error rebuilt", err)
	}
}

func TestStateGateDoesNotInventScanSuccess(t *testing.T) {
	f := newFixture(t)
	f.create(t, "gate")
	paths := f.s.SessionPaths("gate")
	write(t, paths.Events, "{\"seq\":1,\"ts\":\"2024-01-01\",\"role\":\"user\",\"kind\":\"message\",\"text\":\"external row\",\"refs\":[]}\n")
	stats, err := f.s.SyncIndex(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if stats["scannedEvents"] != 0 || stats["upsertedEvents"] != 0 {
		t.Fatal(stats)
	}
	state := mustJSON(t, paths.State)
	state["lastEventSeq"] = "1"
	writeJSON(t, paths.State, state)
	stats, err = f.s.SyncIndex(context.Background(), true)
	if err != nil || stats["scannedEvents"] != 0 {
		t.Fatal("string seq should not open incremental gate", stats, err)
	}
	state["lastEventSeq"] = 1
	writeJSON(t, paths.State, state)
	stats, err = f.s.SyncIndex(context.Background(), true)
	if err != nil || stats["scannedEvents"] != 1 || stats["upsertedEvents"] != 1 {
		t.Fatal(stats, err)
	}
}
