package team_test

import (
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExplicitSnapshotRestore(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src/dir"), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "src/file")
	os.WriteFile(file, []byte("before"), 0600)
	os.WriteFile(filepath.Join(root, "src/dir/item"), []byte("directory"), 0600)
	manifest, snapshot, err := state.CreateSnapshot(root, "synthetic", dag.Job{ID: "phase.implement", Role: "implementer"}, dag.Phase{ID: "implement", Prefixes: []string{"src/file", "src/dir", "new"}}, time.UnixMilli(1700000000000))
	if err != nil || len(snapshot.Targets) != 3 {
		t.Fatal(snapshot, err)
	}
	os.WriteFile(file, []byte("after"), 0600)
	os.WriteFile(filepath.Join(root, "new"), []byte("new"), 0600)
	_, err = state.Restore(root, manifest, true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	if string(raw) != "after" {
		t.Fatal("dry-run mutated file")
	}
	entries, err := state.Restore(root, manifest, false, time.Now())
	if err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
	raw, _ = os.ReadFile(file)
	if string(raw) != "before" {
		t.Fatal("restore failed")
	}
	if _, err = os.Stat(filepath.Join(root, "new")); !os.IsNotExist(err) {
		t.Fatal("missing target not removed")
	}
	os.Remove(filepath.Join(root, snapshot.Backup, "src/file"))
	if _, err = state.Restore(root, manifest, false, time.Now()); err == nil {
		t.Fatal("missing backup accepted")
	}
}
func TestReplayCurrentPlanAndUnknownCleanup(t *testing.T) {
	_, d := controlledGraph()
	next, view := state.ApplyReplay(d, state.Replay{Artifact: "old.json", Blocked: []string{"c"}, Seeds: []dag.Run{{ID: "a", Status: "completed"}, {ID: "b", Status: "unknown"}}})
	if !view.Enabled || len(next.Jobs) != 1 || len(next.Seeds) != 2 {
		t.Fatal(next, view)
	}
	_, view = state.ApplyReplay(d, state.Replay{Blocked: []string{"gone"}})
	if view.Enabled || view.Reason != "blocked-jobs-not-found-in-current-plan" {
		t.Fatal(view)
	}
	if state.GuardReplay(context.Background(), nil, "old.json") == nil {
		t.Fatal("unknown cleanup admitted replay")
	}
}

type contextFixture struct {
	fail                string
	events, checkpoints int
}

func (f *contextFixture) Event(context.Context, map[string]any) (int, error) {
	f.events++
	if f.fail == "event" {
		return 0, errors.New("event fault")
	}
	return 1, nil
}
func (f *contextFixture) Checkpoint(context.Context, map[string]any) (int, error) {
	f.checkpoints++
	if f.fail == "checkpoint" {
		return 0, errors.New("checkpoint fault")
	}
	return 2, nil
}

type writerFixture struct {
	count, fail int
	path        string
}

func (f *writerFixture) Write(p string, v any) error {
	f.count++
	f.path = p
	if f.count == f.fail {
		return errors.New("write fault")
	}
	return (state.FileEvidenceWriter{}).Write(p, v)
}
func TestEvidencePartialCommitOrdering(t *testing.T) {
	for _, fault := range []string{"", "artifact", "event", "checkpoint", "rewrite"} {
		t.Run(fault, func(t *testing.T) {
			port := &contextFixture{fail: fault}
			writer := &writerFixture{}
			if fault == "artifact" {
				writer.fail = 1
			}
			if fault == "rewrite" {
				writer.fail = 2
			}
			input := state.EvidenceInput{Session: "synthetic", Mode: "dry-run", Artifact: "artifact.json", AbsoluteArtifact: filepath.Join(t.TempDir(), "artifact.json"), Payload: map[string]any{"source": "fixture"}, OK: true}
			result, err := state.PersistEvidence(context.Background(), input, port, writer)
			if fault == "artifact" {
				if err == nil || port.events != 0 {
					t.Fatal(result, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if result.Persisted != (fault == "") {
				t.Fatal(result)
			}
			if fault == "event" && port.checkpoints != 0 {
				t.Fatal("checkpoint after event rejection")
			}
			if _, err = os.Stat(input.AbsoluteArtifact); err != nil {
				t.Fatal("partial artifact lost", err)
			}
		})
	}
}
