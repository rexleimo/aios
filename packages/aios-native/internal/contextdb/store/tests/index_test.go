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

func TestIncrementalAndRebuildActualSQLiteDifferential(t *testing.T) {
	ctx := context.Background()
	native, js := newFixture(t), newFixture(t)
	for _, f := range []*fixture{native, js} {
		f.js("create", contextdb.Record{"sessionId": "legacy", "agent": "a", "project": "p", "goal": "g"})
		paths := f.s.SessionPaths("legacy")
		if err := os.Remove(paths.State); err != nil {
			t.Fatal(err)
		}
		write(t, paths.Events, "{bad\n{\"role\":\"user\",\"kind\":\"legacy\",\"text\":\"row one\",\"refs\":\" b \",\"turn\":{\"turnId\":\"x\"}}\n{\"seq\":4.9,\"ts\":\"2024-01-01T00:00:00.000Z\",\"role\":\"assistant\",\"kind\":\"answer\",\"text\":\"row four\",\"refs\":[\"z\",\"a\"]}\n")
		write(t, paths.Checkpoints, "{bad\n{\"status\":\"done\",\"summary\":\"legacy checkpoint\",\"telemetry\":{\"cost\":{\"inputTokens\":3,\"outputTokens\":2}}}\n")
	}
	got, err := native.s.SyncIndex(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	want := js.js("sync", contextdb.Record{"force": true})
	equalJSON(t, syncComparable(got), syncComparable(want))
	equalJSON(t, native.js("snapshot", contextdb.Record{"sessionId": "legacy"}), js.js("snapshot", contextdb.Record{"sessionId": "legacy"}))
	got, err = native.s.SyncIndex(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), syncComparable(js.js("sync", contextdb.Record{})))
	if got["skippedByThrottle"] != true {
		t.Fatal(got)
	}
	native.advance(1500 * time.Millisecond)
	js.advance(1500 * time.Millisecond)
	got, err = native.s.SyncIndex(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), syncComparable(js.js("sync", contextdb.Record{})))
	got, err = native.s.RebuildIndex(ctx)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), syncComparable(js.js("rebuild", contextdb.Record{})))
	counts, err := native.s.Index.Counts(ctx)
	if err != nil || counts.Events != 2 || counts.Checkpoints != 1 || counts.Sessions != 1 {
		t.Fatal(counts, err)
	}
}

// failureIndex injects only cache failure boundaries. Its backing implementation
// remains the real TS SQLite driver; these fault tests do not prove native SQL.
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
	err = f.s.WithSidecarRead(context.Background(), func(db contextdb.Index) error { _, err := db.EventByID(context.Background(), "recover#1"); return err })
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
