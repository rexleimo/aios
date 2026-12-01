package facts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func snapshotRead(workspace, name string) string {
	raw, err := os.ReadFile(filepath.Join(workspace, name))
	if err != nil {
		return ""
	}
	return string(raw)
}

// Snapshot re-reads the restored workspace and re-derives the manifest match
// instead of trusting the candidate's own summary.
func Snapshot(op string, originalInputs, raw json.RawMessage, workspace string) (map[string]any, error) {
	var in fixtures.SnapshotInput
	if err := text16.Unmarshal(originalInputs, &in); err != nil {
		return nil, err
	}
	var value fixtures.SnapshotResult
	if err := text16.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	fields := map[string]any{}
	actions := map[string]string{}
	for _, entry := range value.Entries {
		actions[entry.Path] = entry.Action
	}
	match := value.Snapshot != nil && len(value.Entries) == len(value.Snapshot.Targets)
	if value.Snapshot != nil {
		for _, target := range value.Snapshot.Targets {
			want := "remove"
			if target.Existed {
				want = "restore"
			}
			match = match && actions[target.Path] == want
		}
	}
	fileAfter := snapshotRead(workspace, "existing-file")
	childAfter := snapshotRead(workspace, filepath.Join("existing-dir", "child.txt"))
	_, statErr := os.Stat(filepath.Join(workspace, "missing-target"))
	missingAfter := statErr == nil
	match = match && fileAfter == "original-file" && childAfter == "original-child" && !missingAfter
	fields["restoreAndRemoveMatchManifest"] = match
	applied := value.AppliedWrites
	if in.DryRun {
		applied = 0
		if fileAfter != "mutated-file" || childAfter != "mutated-child" || !missingAfter {
			applied = -1
		}
	}
	fields["applyWrites"] = applied
	fields["hardcodedSourceSnapshotPathRetained"] = strings.HasPrefix(value.ManifestPath, ".aios/context-db/sessions/snapshot-session/artifacts/")
	fields["failureReported"] = strings.TrimSpace(value.RestoreError) != ""
	fields["automaticRollbackInvented"] = fileAfter == "original-file" && childAfter == "original-child"
	fields["restoreActions"] = value.Entries
	return fields, nil
}
