package store_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestNativeSQLiteFactoryCanonicalLifecycle(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := os.Stat(f.s.Root); !os.IsNotExist(err) {
		t.Fatal("native IndexFactory made Open eager", err)
	}

	input := contextdb.Record{
		"sessionId": "native",
		"agent":     "a",
		"project":   "p",
		"goal":      "native SQLite compatibility",
		"tags":      []string{"go"},
	}
	meta, err := f.s.CreateSession(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, meta, contextdb.Record{
		"schemaVersion": 1,
		"sessionId":     "native",
		"agent":         "a",
		"project":       "p",
		"goal":          "native SQLite compatibility",
		"tags":          []string{"go"},
		"status":        "running",
		"createdAt":     "2026-11-27T08:00:00.000Z",
		"updatedAt":     "2026-11-27T08:00:00.000Z",
	})

	event := contextdb.Record{
		"sessionId": "native",
		"role":      "user",
		"text":      "native SQLite 中文 😀",
		"refs":      []string{"r", "b"},
		"turn":      contextdb.Record{"turnId": "native-turn", "turnType": "main"},
	}
	row, err := f.s.AppendEvent(ctx, event)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, row, contextdb.Record{
		"seq":  1,
		"ts":   "2026-11-27T08:00:00.000Z",
		"role": "user",
		"kind": "message",
		"text": "native SQLite 中文 😀",
		"refs": []string{"b", "r"},
		"turn": contextdb.Record{"turnId": "native-turn", "turnType": "main"},
	})

	cp := contextdb.Record{
		"sessionId": "native",
		"summary":   "native checkpoint",
		"status":    "done",
		"artifacts": []string{"code.go"},
		"telemetry": contextdb.Record{
			"cost": contextdb.Record{"inputTokens": 1, "outputTokens": 2},
		},
	}
	checkpoint, err := f.s.WriteCheckpoint(ctx, cp)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, checkpoint, contextdb.Record{
		"seq":         1,
		"ts":          "2026-11-27T08:00:00.000Z",
		"status":      "done",
		"summary":     "native checkpoint",
		"nextActions": []string{},
		"artifacts":   []string{"code.go"},
		"telemetry": contextdb.Record{
			"cost": contextdb.Record{"inputTokens": 1, "outputTokens": 2, "totalTokens": 3},
		},
	})

	got, err := f.s.RebuildIndex(ctx)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, syncComparable(got), contextdb.Record{
		"ok":          true,
		"sessions":    1,
		"events":      1,
		"checkpoints": 1,
		"tookMs":      0,
	})
	counts, err := f.s.Index.Counts(ctx)
	if err != nil || counts.Sessions != 1 || counts.Events != 1 || counts.Checkpoints != 1 {
		t.Fatal(counts, err)
	}
	indexed, err := f.s.Index.EventByID(ctx, "native#1")
	if err != nil || indexed == nil {
		t.Fatal(indexed, err)
	}
	if indexed["text"] != "native SQLite 中文 😀" || indexed["role"] != "user" {
		t.Fatalf("unexpected indexed event: %#v", indexed)
	}
	equalJSON(t, indexed["refs"], []string{"b", "r"})
	equalJSON(t, indexed["turn"], contextdb.Record{"turnId": "native-turn", "turnType": "main"})

	checkpoints, err := f.s.Index.SearchCheckpoints(ctx, contextdb.SearchOptions{SessionID: "native", Limit: 10})
	if err != nil || len(checkpoints) != 1 || checkpoints[0]["checkpointId"] != "native#C1" {
		t.Fatal(checkpoints, err)
	}
	equalJSON(t, checkpoints[0]["telemetry"], contextdb.Record{
		"cost": contextdb.Record{"inputTokens": 1, "outputTokens": 2, "totalTokens": 3},
	})

	got, err = f.s.SyncIndex(ctx, true)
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
		"scannedEvents":       0,
		"upsertedEvents":      0,
		"scannedCheckpoints":  0,
		"upsertedCheckpoints": 0,
		"tookMs":              0,
		"syncedAt":            "2026-11-27T08:00:00.000Z",
	})
}

func TestNativeSQLiteMissingSidecarRebuiltFromCanonicalFiles(t *testing.T) {
	f := newFixture(t)
	paths := f.s.SessionPaths("legacy")
	writeJSON(t, paths.Meta, contextdb.Record{
		"schemaVersion": 1,
		"sessionId":     "legacy",
		"agent":         "a",
		"project":       "p",
		"goal":          "g",
		"tags":          []string{},
		"status":        "running",
		"createdAt":     "2024-01-01T00:00:00.000Z",
		"updatedAt":     "2024-01-01T00:00:00.000Z",
	})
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

func TestNativeLegacyTimestampProjection(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.create(t, "dates")
	cases := []struct {
		ts    string
		epoch int64
	}{
		{"2024-02-30", time.Date(2024, 2, 30, 0, 0, 0, 0, time.UTC).UnixMilli()},
		{"2024-01-02T03:04:05", time.Date(2024, 1, 2, 3, 4, 5, 0, time.Local).UnixMilli()},
		{"2024-01-02T24:00:00Z", time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC).UnixMilli()},
		{"2024-01-02T03:04:05.123456Z", time.Date(2024, 1, 2, 3, 4, 5, 123*int(time.Millisecond), time.UTC).UnixMilli()},
		{"bad", 0},
	}
	rows := make([]string, 0, len(cases))
	for i, tc := range cases {
		row := contextdb.Record{"seq": i + 1, "ts": tc.ts, "role": "user", "kind": "message", "text": tc.ts, "refs": []string{}}
		data, err := text16.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, string(data))
	}
	write(t, f.s.SessionPaths("dates").Events, strings.Join(rows, "\n")+"\n")
	if _, err := f.s.RebuildIndex(ctx); err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		indexed, err := f.s.Index.EventByID(ctx, fmt.Sprintf("dates#%d", i+1))
		if err != nil || indexed == nil {
			t.Fatalf("event %d (%q) missing: %v", i+1, tc.ts, err)
		}
		if indexed["ts"] != tc.ts {
			t.Fatalf("event %d ts = %v, want %q", i+1, indexed["ts"], tc.ts)
		}
		if indexed["tsEpoch"] != float64(tc.epoch) {
			t.Fatalf("event %d (%q) tsEpoch = %v, want %d", i+1, tc.ts, indexed["tsEpoch"], tc.epoch)
		}
	}
}

func TestNativeCorruptSidecarRecoveryRetainsCanonicalBytes(t *testing.T) {
	f := newFixture(t)
	paths := f.s.SessionPaths("corrupt")
	writeJSON(t, paths.Meta, contextdb.Record{
		"schemaVersion": 1,
		"sessionId":     "corrupt",
		"agent":         "a",
		"project":       "p",
		"goal":          "g",
		"tags":          []string{},
		"status":        "running",
		"createdAt":     "2024-01-01T00:00:00.000Z",
		"updatedAt":     "2024-01-01T00:00:00.000Z",
	})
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
