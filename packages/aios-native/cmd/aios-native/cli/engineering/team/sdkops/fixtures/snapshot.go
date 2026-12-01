package fixtures

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// SnapshotInput is the original finite snapshot-rollback fixture surface.
type SnapshotInput struct {
	Targets           []string `json:"targets"`
	DryRun            bool     `json:"dryRun"`
	CustomContextRoot bool     `json:"customContextDbRoot"`
	BackupMissing     bool     `json:"backupMissing"`
	PartialApplyFault bool     `json:"partialApplyFault"`
}

type SnapshotResult struct {
	ManifestPath  string               `json:"manifestPath"`
	Snapshot      *state.Snapshot      `json:"snapshot"`
	Entries       []state.RestoreEntry `json:"entries"`
	RestoreError  string               `json:"restoreError"`
	AppliedWrites int                  `json:"appliedWrites"`
	FileAfter     string               `json:"existingFileAfter"`
	ChildAfter    string               `json:"existingChildAfter"`
	MissingAfter  bool                 `json:"missingTargetAfter"`
	DryRun        bool                 `json:"dryRun"`
}

func snapshotSeed(root, target string) error {
	if strings.Contains(target, "missing") {
		return nil
	}
	if strings.Contains(target, "dir") {
		if err := os.MkdirAll(filepath.Join(root, target), 0755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(root, target, "child.txt"), []byte("original-child"), 0644)
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, target)), 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, target), []byte("original-file"), 0644)
}

func snapshotMutate(root, target string) error {
	if strings.Contains(target, "missing") {
		return os.WriteFile(filepath.Join(root, target), []byte("created-after-snapshot"), 0644)
	}
	if strings.Contains(target, "dir") {
		return os.WriteFile(filepath.Join(root, target, "child.txt"), []byte("mutated-child"), 0644)
	}
	return os.WriteFile(filepath.Join(root, target), []byte("mutated-file"), 0644)
}

// Snapshot drives the canonical state.CreateSnapshot and state.Restore over a
// finite workspace; it never re-implements manifest ordering or validation.
func Snapshot(raw json.RawMessage, workspace string) (SnapshotResult, error) {
	var in SnapshotInput
	if err := text16.Unmarshal(raw, &in); err != nil {
		return SnapshotResult{}, err
	}
	if len(in.Targets) == 0 {
		in.Targets = []string{"existing-file", "existing-dir", "missing-target"}
	}
	for _, target := range in.Targets {
		if err := snapshotSeed(workspace, target); err != nil {
			return SnapshotResult{}, err
		}
	}
	now := time.UnixMilli(1700000000000)
	job := dag.Job{ID: "snapshot-job"}
	phase := dag.Phase{ID: "snapshot-phase", Prefixes: in.Targets}
	manifest, snapshot, err := state.CreateSnapshot(workspace, "snapshot-session", job, phase, now)
	if err != nil {
		return SnapshotResult{}, err
	}
	if snapshot == nil {
		return SnapshotResult{}, os.ErrNotExist
	}
	for _, target := range in.Targets {
		if err := snapshotMutate(workspace, target); err != nil {
			return SnapshotResult{}, err
		}
	}
	if in.BackupMissing {
		_ = os.RemoveAll(filepath.Join(workspace, snapshot.Backup, in.Targets[0]))
	}
	entries, restoreErr := state.Restore(workspace, manifest, in.DryRun, now)
	result := SnapshotResult{ManifestPath: manifest, Snapshot: snapshot, Entries: entries, DryRun: in.DryRun}
	if restoreErr != nil {
		result.RestoreError = restoreErr.Error()
	}
	if !in.DryRun && restoreErr == nil {
		result.AppliedWrites = len(entries)
	}
	fileAfter, _ := os.ReadFile(filepath.Join(workspace, "existing-file"))
	result.FileAfter = string(fileAfter)
	childAfter, _ := os.ReadFile(filepath.Join(workspace, "existing-dir", "child.txt"))
	result.ChildAfter = string(childAfter)
	_, statErr := os.Stat(filepath.Join(workspace, "missing-target"))
	result.MissingAfter = statErr == nil
	return result, nil
}
