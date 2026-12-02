package entropy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/lifecycle/govern/entropy"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
)

type fixtureFile struct {
	Name, Body string
	Mtime      int64
}

type fixture struct {
	ID, Mode      string
	SessionID     *string
	Retain        int
	Now           int64
	Files         []fixtureFile
	Checkpoints   []json.RawMessage
	CheckpointRaw *string
	BlockArchive  bool
}

func mustWrite(t *testing.T, file string, body []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, body, 0644); err != nil {
		t.Fatal(err)
	}
}

func fixtureTree(t *testing.T, spec fixture) (string, string) {
	t.Helper()
	root := t.TempDir()
	db := filepath.Join(root, ".aios", "context-db")
	session := filepath.Join(db, "sessions", "entropy-session")
	artifacts := filepath.Join(session, "artifacts")
	if err := os.MkdirAll(artifacts, 0755); err != nil {
		t.Fatal(err)
	}
	for _, file := range spec.Files {
		target := filepath.Join(artifacts, file.Name)
		mustWrite(t, target, []byte(file.Body))
		when := time.UnixMilli(file.Mtime)
		if err := os.Chtimes(target, when, when); err != nil {
			t.Fatal(err)
		}
	}
	// Non-regular directory matching dispatch-run-*.json must always be ignored.
	if err := os.Mkdir(filepath.Join(artifacts, "dispatch-run-directory.json"), 0755); err != nil {
		t.Fatal(err)
	}
	if spec.BlockArchive {
		mustWrite(t, filepath.Join(session, "archive"), []byte("archive intentionally unavailable"))
	}
	if spec.CheckpointRaw != nil {
		mustWrite(t, filepath.Join(session, "l1-checkpoints.jsonl"), []byte(*spec.CheckpointRaw))
	} else if len(spec.Checkpoints) > 0 {
		raw := []byte{}
		for _, row := range spec.Checkpoints {
			var compact bytes.Buffer
			if err := json.Compact(&compact, row); err != nil {
				t.Fatal(err)
			}
			raw = append(raw, compact.Bytes()...)
			raw = append(raw, '\n')
		}
		mustWrite(t, filepath.Join(session, "l1-checkpoints.jsonl"), raw)
	}
	return root, db
}

func TestEntropySelectionArchivingManifestRestorationAndErrors(t *testing.T) {
	engine, err := icu.New()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	oldT1 := now - int64(72*time.Hour/time.Millisecond)
	oldT2 := now - int64(48*time.Hour/time.Millisecond)
	oldT3 := now - int64(36*time.Hour/time.Millisecond)
	freshT := now - int64(2*time.Hour/time.Millisecond)
	newestT := now - int64(1*time.Hour/time.Millisecond)
	refPath := ".aios/context-db/sessions/entropy-session/artifacts/dispatch-run-old-ref.json"

	baseFiles := []fixtureFile{
		{Name: "dispatch-run-newest.json", Body: `{"id":"newest"}`, Mtime: newestT},
		{Name: "dispatch-run-fresh.json", Body: `{"id":"fresh"}`, Mtime: freshT},
		{Name: "dispatch-run-old-ref.json", Body: `{"id":"ref"}`, Mtime: oldT3},
		{Name: "dispatch-run-old-a.json", Body: `{"id":"old-a"}`, Mtime: oldT2},
		{Name: "dispatch-run-old-b.json", Body: `{"id":"old-b"}`, Mtime: oldT1},
		{Name: "notes.txt", Body: "non-dispatch ignored", Mtime: oldT1},
	}

	t.Run("dry-run-selects-without-mutating", func(t *testing.T) {
		spec := fixture{
			ID: "dry-run", Mode: "dry-run", Retain: 1, Now: now, Files: baseFiles,
			Checkpoints: []json.RawMessage{json.RawMessage(`{"artifacts":["` + refPath + `"]}`)},
		}
		root, db := fixtureTree(t, spec)
		report, err := entropy.Execute(context.Background(), entropy.Config{
			Workspace: root, ContextDBRoot: db, Compare: engine.Compare,
			Now: func() time.Time { return time.UnixMilli(now) },
		}, entropy.Options{SessionID: "entropy-session", Mode: "dry-run", Retain: 1, MinAgeHours: 24})
		if err != nil {
			t.Fatal(err)
		}
		if report.ScannedCount == nil || *report.ScannedCount != 5 {
			t.Fatalf("expected 5 scanned dispatch artifacts, got %#v", report.ScannedCount)
		}
		if len(report.Keep) != 1 || !strings.HasSuffix(report.Keep[0], "dispatch-run-newest.json") {
			t.Fatalf("unexpected keep set: %#v", report.Keep)
		}
		if len(report.SkippedFresh) != 1 || !strings.HasSuffix(report.SkippedFresh[0].Path, "dispatch-run-fresh.json") {
			t.Fatalf("unexpected skipped-fresh set: %#v", report.SkippedFresh)
		}
		if len(report.SkippedReferenced) != 1 || report.SkippedReferenced[0].Path != refPath {
			t.Fatalf("unexpected skipped-referenced set: %#v", report.SkippedReferenced)
		}
		if report.CandidateCount != 2 || report.ArchivedCount != 0 || report.ManifestPath != "" {
			t.Fatalf("dry-run mutated or miscounted: %#v", report)
		}
		for _, f := range baseFiles {
			if _, statErr := os.Stat(filepath.Join(db, "sessions", "entropy-session", "artifacts", f.Name)); statErr != nil {
				t.Fatalf("dry-run removed %s: %v", f.Name, statErr)
			}
		}
	})

	t.Run("auto-archives-writes-manifest-and-restores", func(t *testing.T) {
		spec := fixture{
			ID: "auto", Mode: "auto", Retain: 1, Now: now, Files: baseFiles,
			Checkpoints: []json.RawMessage{json.RawMessage(`{"artifacts":["` + refPath + `"]}`)},
		}
		root, db := fixtureTree(t, spec)
		report, err := entropy.Execute(context.Background(), entropy.Config{
			Workspace: root, ContextDBRoot: db, Compare: engine.Compare,
			Now: func() time.Time { return time.UnixMilli(now) },
		}, entropy.Options{SessionID: "entropy-session", Mode: "auto", Retain: 1, MinAgeHours: 24})
		if err != nil {
			t.Fatal(err)
		}
		if report.ArchivedCount != 2 || report.CandidateCount != 2 || report.ManifestPath == "" {
			t.Fatalf("expected 2 archived artifacts with manifest, got %#v", report)
		}
		manifestBody, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(report.ManifestPath)))
		if err != nil {
			t.Fatal(err)
		}
		var manifest entropy.Manifest
		if err := json.Unmarshal(manifestBody, &manifest); err != nil {
			t.Fatal(err)
		}
		if manifest.SchemaVersion != 1 || manifest.ArchivedCount != 2 || len(manifest.Archived) != 2 {
			t.Fatalf("invalid rollback manifest: %#v", manifest)
		}
		// Independently restore archived files using only manifest entries.
		for _, rec := range manifest.Archived {
			if err := os.Rename(filepath.Join(root, filepath.FromSlash(rec.To)), filepath.Join(root, filepath.FromSlash(rec.From))); err != nil {
				t.Fatalf("restore %s -> %s: %v", rec.To, rec.From, err)
			}
		}
		for _, f := range baseFiles {
			got, err := os.ReadFile(filepath.Join(db, "sessions", "entropy-session", "artifacts", f.Name))
			if err != nil || string(got) != f.Body {
				t.Fatalf("post-restore mismatch for %s: %q %v", f.Name, got, err)
			}
		}
	})

	t.Run("invalid-mode-rejected", func(t *testing.T) {
		root, db := fixtureTree(t, fixture{ID: "bad-mode", Now: now})
		if _, err := entropy.Execute(context.Background(), entropy.Config{Workspace: root, ContextDBRoot: db, Compare: engine.Compare}, entropy.Options{SessionID: "entropy-session", Mode: "bogus"}); err == nil {
			t.Fatal("invalid mode accepted")
		}
	})

	t.Run("invalid-session-rejected", func(t *testing.T) {
		root, db := fixtureTree(t, fixture{ID: "bad-session", Now: now})
		for _, bad := range []string{"", "   \t\n"} {
			if _, err := entropy.Execute(context.Background(), entropy.Config{Workspace: root, ContextDBRoot: db, Compare: engine.Compare}, entropy.Options{SessionID: bad, Mode: "dry-run"}); err == nil {
				t.Fatalf("empty/whitespace session %q accepted", bad)
			}
		}
		if _, err := entropy.Execute(context.Background(), entropy.Config{}, entropy.Options{SessionID: "entropy-session", Mode: "dry-run"}); err == nil {
			t.Fatal("missing workspace/contextdb root accepted")
		}
	})

	t.Run("corrupted-checkpoint-jsonl-rejected", func(t *testing.T) {
		raw := "{not-json\n"
		root, db := fixtureTree(t, fixture{ID: "bad-ckpt", Now: now, Files: baseFiles, CheckpointRaw: &raw})
		if _, err := entropy.Execute(context.Background(), entropy.Config{Workspace: root, ContextDBRoot: db, Compare: engine.Compare}, entropy.Options{SessionID: "entropy-session", Mode: "dry-run", Retain: 1, MinAgeHours: 24}); err == nil {
			t.Fatal("corrupted checkpoint JSONL accepted")
		}
	})

	t.Run("blocked-archive-root-fails-loudly", func(t *testing.T) {
		root, db := fixtureTree(t, fixture{ID: "blocked-archive", Now: now, Files: baseFiles, BlockArchive: true})
		if _, err := entropy.Execute(context.Background(), entropy.Config{Workspace: root, ContextDBRoot: db, Compare: engine.Compare, Now: func() time.Time { return time.UnixMilli(now) }}, entropy.Options{SessionID: "entropy-session", Mode: "auto", Retain: 1, MinAgeHours: 24}); err == nil {
			t.Fatal("blocked archive directory succeeded")
		}
	})

	t.Run("recent-20-checkpoint-window-enforced", func(t *testing.T) {
		ckpts := make([]json.RawMessage, 0, 21)
		// Entry #1 is outside the trailing 20-checkpoint window, so old-a becomes eligible.
		oldAPath := ".aios/context-db/sessions/entropy-session/artifacts/dispatch-run-old-a.json"
		ckpts = append(ckpts, json.RawMessage(`{"artifacts":["`+oldAPath+`"]}`))
		for i := 0; i < 20; i++ {
			ckpts = append(ckpts, json.RawMessage(`{"artifacts":["`+refPath+`"]}`))
		}
		root, db := fixtureTree(t, fixture{ID: "window-20", Now: now, Files: baseFiles, Checkpoints: ckpts})
		report, err := entropy.Execute(context.Background(), entropy.Config{Workspace: root, ContextDBRoot: db, Compare: engine.Compare, Now: func() time.Time { return time.UnixMilli(now) }}, entropy.Options{SessionID: "entropy-session", Mode: "dry-run", Retain: 1, MinAgeHours: 24})
		if err != nil {
			t.Fatal(err)
		}
		if report.CandidateCount != 2 || len(report.SkippedReferenced) != 1 {
			t.Fatalf("expected 20-checkpoint window to drop oldest ref: %#v", report)
		}
	})
}

func TestCancellationAndEvidenceFailuresRemainVisible(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := entropy.Execute(ctx, entropy.Config{}, entropy.Options{SessionID: "session", Mode: "auto"}); err == nil {
		t.Fatal("cancellation swallowed")
	}
	root := t.TempDir()
	report, err := entropy.Execute(context.Background(), entropy.Config{Workspace: root, ContextDBRoot: filepath.Join(root, ".aios", "context-db")}, entropy.Options{SessionID: "session", Mode: "dry-run", PersistEvidence: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Evidence.Persisted || report.Evidence.Error != "canonical entropy evidence writer unavailable" || report.Evidence.FailureCategory != "entropy-gc-error" {
		t.Fatalf("missing evidence falsely acknowledged: %#v", report.Evidence)
	}
	off, err := entropy.Execute(ctx, entropy.Config{}, entropy.Options{Mode: "off", PersistEvidence: true})
	if err != nil || off.Evidence.Reason != "mode-off" || off.Evidence.Persisted {
		t.Fatalf("off performed work: %#v %v", off, err)
	}
}
