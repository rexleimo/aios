package store_test

import (
	"context"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Native factory integration is mandatory now that the independent SQLite
// implementation is available; the TS adapter remains a differential oracle.
func nativeFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	s, err := store.Open(store.Config{Workspace: f.s.WorkspaceRoot, Env: map[string]string{"AIOS_HOME": f.s.LookupEnv("AIOS_HOME"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}, Now: f.s.Now, IndexFactory: func(path string) (contextdb.Index, error) { return sqlite.Open(path) }})
	if err != nil {
		t.Fatal(err)
	}
	f.s = s
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return f
}

func TestNativeSQLiteFactoryCanonicalDifferential(t *testing.T) {
	ctx := context.Background()
	native, js := nativeFixture(t), newFixture(t)
	if _, err := os.Stat(native.s.Root); !os.IsNotExist(err) {
		t.Fatal("native IndexFactory made Open eager", err)
	}
	input := contextdb.Record{"sessionId": "native", "agent": "a", "project": "p", "goal": "native SQLite compatibility", "tags": []string{"go"}}
	meta, err := native.s.CreateSession(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, meta, js.js("create", input))
	event := contextdb.Record{"sessionId": "native", "role": "user", "text": "native SQLite 中文 😀", "refs": []string{"r", "b"}, "turn": contextdb.Record{"turnId": "native-turn", "turnType": "main"}}
	row, err := native.s.AppendEvent(ctx, event)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, row, js.js("append", event))
	cp := contextdb.Record{"sessionId": "native", "summary": "native checkpoint", "status": "done", "artifacts": []string{"code.go"}, "telemetry": contextdb.Record{"cost": contextdb.Record{"inputTokens": 1, "outputTokens": 2}}}
	checkpoint, err := native.s.WriteCheckpoint(ctx, cp)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, checkpoint, js.js("checkpoint", cp))
	equalJSON(t, native.js("snapshot", contextdb.Record{"sessionId": "native"}), js.js("snapshot", contextdb.Record{"sessionId": "native"}))
	// Release the independent TS reader connection before destructive cache
	// recreation. Canonical files are retained by both implementations.
	native.o.must("index.close", contextdb.Record{"path": native.s.DBPath})
	got, err := native.s.RebuildIndex(ctx)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), syncComparable(js.js("rebuild", contextdb.Record{})))
	counts, err := native.s.Index.Counts(ctx)
	if err != nil || counts.Sessions != 1 || counts.Events != 1 || counts.Checkpoints != 1 {
		t.Fatal(counts, err)
	}
	indexed, err := native.s.Index.EventByID(ctx, "native#1")
	if err != nil || indexed == nil {
		t.Fatal(indexed, err)
	}
	got, err = native.s.SyncIndex(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), syncComparable(js.js("sync", contextdb.Record{"force": true})))
}

func TestNativeSQLiteMissingSidecarRebuiltFromCanonicalFiles(t *testing.T) {
	f := nativeFixture(t)
	paths := f.s.SessionPaths("legacy")
	writeJSON(t, paths.Meta, contextdb.Record{"schemaVersion": 1, "sessionId": "legacy", "agent": "a", "project": "p", "goal": "g", "tags": []string{}, "status": "running", "createdAt": "2024-01-01T00:00:00.000Z", "updatedAt": "2024-01-01T00:00:00.000Z"})
	write(t, paths.Events, "{broken\n{\"seq\":1,\"ts\":\"2024-01-01T00:00:00.000Z\",\"role\":\"user\",\"kind\":\"message\",\"text\":\"canonical recovery\",\"refs\":[]}\n")
	var row contextdb.Record
	err := f.s.WithSidecarRead(context.Background(), func(index contextdb.Index) error {
		var err error
		row, err = index.EventByID(context.Background(), "legacy#1")
		return err
	})
	if err != nil || row == nil || row["text"] != "canonical recovery" {
		t.Fatal(row, err)
	}
	counts, err := f.s.Index.Counts(context.Background())
	if err != nil || counts.Sessions != 1 || counts.Events != 1 {
		t.Fatal(counts, err)
	}
}

func TestNativeLegacyTimestampProjectionMatchesTS(t *testing.T) {
	ctx := context.Background()
	native, js := nativeFixture(t), newFixture(t)
	for _, f := range []*fixture{native, js} {
		f.create(t, "dates")
		rows := []string{}
		for i, ts := range []string{"2024-02-30", "2024-01-02T03:04:05", "2024-01-02T24:00:00Z", "2024-01-02T03:04:05.123456Z", "bad"} {
			row := contextdb.Record{"seq": i + 1, "ts": ts, "role": "user", "kind": "message", "text": ts, "refs": []string{}}
			data, err := text16.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, string(data))
		}
		write(t, f.s.SessionPaths("dates").Events, strings.Join(rows, "\n")+"\n")
	}
	if _, err := native.s.RebuildIndex(ctx); err != nil {
		t.Fatal(err)
	}
	js.js("rebuild", contextdb.Record{})
	equalJSON(t, native.js("snapshot", contextdb.Record{"sessionId": "dates"}), js.js("snapshot", contextdb.Record{"sessionId": "dates"}))
}

func TestNativeCorruptSidecarRecoveryRetainsCanonicalBytes(t *testing.T) {
	f := nativeFixture(t)
	paths := f.s.SessionPaths("corrupt")
	writeJSON(t, paths.Meta, contextdb.Record{"schemaVersion": 1, "sessionId": "corrupt", "agent": "a", "project": "p", "goal": "g", "tags": []string{}, "status": "running", "createdAt": "2024-01-01T00:00:00.000Z", "updatedAt": "2024-01-01T00:00:00.000Z"})
	write(t, paths.Events, "{\"seq\":1,\"ts\":\"2024-01-01T00:00:00.000Z\",\"role\":\"user\",\"kind\":\"message\",\"text\":\"survives corruption\",\"refs\":[]}\n")
	metaBefore, eventBefore := read(t, paths.Meta), read(t, paths.Events)
	write(t, f.s.DBPath, "deliberately not a SQLite database\n")
	var row contextdb.Record
	err := f.s.WithSidecarRead(context.Background(), func(index contextdb.Index) error {
		var err error
		row, err = index.EventByID(context.Background(), "corrupt#1")
		return err
	})
	if err != nil || row == nil || row["text"] != "survives corruption" {
		t.Fatal(row, err)
	}
	if read(t, paths.Meta) != metaBefore || read(t, paths.Events) != eventBefore {
		t.Fatal("cache recovery modified canonical files")
	}
	counts, err := f.s.Index.Counts(context.Background())
	if err != nil || counts.Sessions != 1 || counts.Events != 1 {
		t.Fatal(counts, err)
	}
}

func TestNativeLoneSurrogateSidecarDifferential(t *testing.T) {
	native, js := nativeFixture(t), newFixture(t)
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
	options := contextdb.Record{"sessionId": "surrogate", "units": true}
	compareSnapshotFields(t, native, js, options)
	// Reindex JS-authored escaped JSON through the real native SQLite factory.
	native.o.must("index.close", contextdb.Record{"path": native.s.DBPath})
	if _, err := native.s.RebuildIndex(ctx); err != nil {
		t.Fatal(err)
	}
	compareSnapshotFields(t, native, js, options)
}

func compareSnapshotFields(t *testing.T, native, js *fixture, options contextdb.Record) {
	t.Helper()
	got, want := record(native.js("snapshot", options)), record(js.js("snapshot", options))
	keys := []string{}
	for key := range want {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		t.Run(key, func(t *testing.T) { equalJSON(t, got[key], want[key]) })
	}
}
