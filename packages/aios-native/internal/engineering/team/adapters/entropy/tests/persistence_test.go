package entropy_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/lifecycle/govern/entropy"
	binding "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/adapters/entropy"
)

func openContext(t *testing.T) *executioncontext.Context {
	t.Helper()
	owner := &executioncontext.Context{Workspace: t.TempDir(), Env: map[string]string{}}
	if err := owner.Open(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	return owner
}
func createSession(t *testing.T, owner *executioncontext.Context) string {
	t.Helper()
	row, err := owner.Data.CreateSession(context.Background(), contextdb.Record{"agent": "entropy-test", "project": "fixture", "goal": "canonical entropy evidence"})
	if err != nil {
		t.Fatal(err)
	}
	id, ok := row["sessionId"].(string)
	if !ok || id == "" {
		t.Fatal(row)
	}
	return id
}
func seedArtifacts(t *testing.T, owner *executioncontext.Context, session string, now time.Time) {
	t.Helper()
	directory := filepath.Join(owner.Data.Root, "sessions", session, "artifacts")
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 3; index++ {
		file := filepath.Join(directory, fmt.Sprintf("dispatch-run-%d.json", index))
		if err := os.WriteFile(file, []byte(fmt.Sprintf("artifact-%d", index)), 0644); err != nil {
			t.Fatal(err)
		}
		when := now.Add(-time.Duration(30+index) * time.Hour)
		if err := os.Chtimes(file, when, when); err != nil {
			t.Fatal(err)
		}
	}
}
func TestActualCanonicalStoreEvidenceAndArchive(t *testing.T) {
	ctx := context.Background()
	owner := openContext(t)
	session := createSession(t, owner)
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	seedArtifacts(t, owner, session, now)
	raw, err := (binding.Adapter{Context: owner, Now: func() time.Time { return now }}).Execute(ctx, binding.Request{Root: owner.Workspace, Session: session, Mode: "auto", Retain: 1, MinAgeHours: 24, PersistEvidence: true})
	if err != nil {
		t.Fatal(err)
	}
	var report domain.Report
	if err = json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.ArchivedCount != 2 || !report.Evidence.Persisted || report.Evidence.EventID != session+"#1" || report.Evidence.CheckpointID != session+"#C1" || report.Evidence.CheckpointStatus != "running" {
		t.Fatalf("canonical effects not acknowledged: %#v", report)
	}
	directory := filepath.Join(owner.Data.Root, "sessions", session)
	events, err := store.ReadJSONL(filepath.Join(directory, "l2-events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	checkpoints, err := store.ReadJSONL(filepath.Join(directory, "l1-checkpoints.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || len(checkpoints) != 1 {
		t.Fatalf("actual records events=%d checkpoints=%d", len(events), len(checkpoints))
	}
	event := events[0]
	if event["kind"] != domain.EventKind || event["text"] != domain.Summary(report) || event["role"] != "assistant" {
		t.Fatalf("event body: %#v", event)
	}
	turn := event["turn"].(map[string]any)
	if turn["turnType"] != "system-maintenance" || turn["environment"] != "entropy-gc" || turn["hindsightStatus"] != "na" || turn["outcome"] != "success" || !strings.HasPrefix(turn["turnId"].(string), "entropy:"+session+":") {
		t.Fatalf("turn metadata: %#v", turn)
	}
	checkpoint := checkpoints[0]
	body, _ := json.Marshal(checkpoint)
	for _, required := range []string{report.ManifestPath, domain.EvidenceText(report, report.Evidence.EventID), "partial", "Review archive manifest"} {
		if !strings.Contains(string(body), required) {
			t.Fatalf("checkpoint missing %q: %s", required, body)
		}
	}
	for _, archive := range report.Archived {
		if _, err = os.Stat(filepath.Join(owner.Workspace, filepath.FromSlash(archive.From))); !os.IsNotExist(err) {
			t.Fatalf("source remains: %v", err)
		}
		bytes, err := os.ReadFile(filepath.Join(owner.Workspace, filepath.FromSlash(archive.To)))
		if err != nil || !strings.HasPrefix(string(bytes), "artifact-") {
			t.Fatalf("actual archive missing: %s %v", bytes, err)
		}
	}
	if _, err = os.Stat(filepath.Join(owner.Workspace, filepath.FromSlash(report.ManifestPath))); err != nil {
		t.Fatal(err)
	}
}

func TestActualCheckpointFailureRetainsErrorAndCommittedEvent(t *testing.T) {
	owner := openContext(t)
	session := createSession(t, owner)
	directory := filepath.Join(owner.Data.Root, "sessions", session)
	checkpointFile := filepath.Join(directory, "l1-checkpoints.jsonl")
	if err := os.WriteFile(checkpointFile, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(checkpointFile, 0444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(checkpointFile, 0644) })
	raw, err := (binding.Adapter{Context: owner}).Execute(context.Background(), binding.Request{Root: owner.Workspace, Session: session, Mode: "dry-run", PersistEvidence: true})
	if err != nil {
		t.Fatal(err)
	}
	var report domain.Report
	if err = json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Evidence.Persisted || report.Evidence.Error == "" || report.Evidence.FailureCategory != "entropy-gc-permission" {
		t.Fatalf("checkpoint failure hidden: %#v", report.Evidence)
	}
	events, err := store.ReadJSONL(filepath.Join(directory, "l2-events.jsonl"))
	if err != nil || len(events) != 1 || events[0]["kind"] != domain.EventKind {
		t.Fatalf("committed event lost: %#v %v", events, err)
	}
	t.Logf("actual canonical checkpoint error retained: %s", report.Evidence.Error)
}

func TestOffNeedsNoCanonicalStoreAndWrongWorkspaceRejected(t *testing.T) {
	raw, err := (binding.Adapter{}).Execute(context.Background(), binding.Request{Mode: "off", PersistEvidence: true})
	if err != nil {
		t.Fatal(err)
	}
	var report domain.Report
	if err = json.Unmarshal(raw, &report); err != nil || report.Evidence.Reason != "mode-off" || report.Evidence.Persisted {
		t.Fatalf("off: %s %v", raw, err)
	}
	owner := openContext(t)
	_, err = (binding.Adapter{Context: owner}).Execute(context.Background(), binding.Request{Root: t.TempDir(), Session: "session", Mode: "auto"})
	if err == nil || !strings.Contains(err.Error(), "workspace differs") {
		t.Fatalf("foreign workspace accepted: %v", err)
	}
}

func TestActualDryRunPersistsWithoutArchiving(t *testing.T) {
	owner := openContext(t)
	session := createSession(t, owner)
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	seedArtifacts(t, owner, session, now)
	raw, err := (binding.Adapter{Context: owner, Now: func() time.Time { return now }}).Execute(context.Background(), binding.Request{Root: owner.Workspace, Session: session, Mode: "dry-run", Retain: 1, MinAgeHours: 24, PersistEvidence: true})
	if err != nil {
		t.Fatal(err)
	}
	var report domain.Report
	if err = json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.CandidateCount != 2 || report.ArchivedCount != 0 || !report.Evidence.Persisted || report.ManifestPath != "" {
		t.Fatalf("dry-run effects: %#v", report)
	}
	directory := filepath.Join(owner.Data.Root, "sessions", session)
	files, err := os.ReadDir(filepath.Join(directory, "artifacts"))
	if err != nil || len(files) != 3 {
		t.Fatalf("dry-run altered artifacts: %d %v", len(files), err)
	}
	if _, err = os.Stat(filepath.Join(directory, "archive")); !os.IsNotExist(err) {
		t.Fatalf("dry-run created archive: %v", err)
	}
	for _, name := range []string{"l2-events.jsonl", "l1-checkpoints.jsonl"} {
		rows, err := store.ReadJSONL(filepath.Join(directory, name))
		if err != nil || len(rows) != 1 {
			t.Fatalf("dry-run canonical evidence %s: %#v %v", name, rows, err)
		}
	}
}
