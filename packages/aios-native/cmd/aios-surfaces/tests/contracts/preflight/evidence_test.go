package preflight_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/diagnostics"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/preflight"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func TestQualityEvidenceUsesRealCanonicalEventCheckpointAndFailureReceipt(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	clock := func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) }
	open := func() *store.Store {
		data, err := store.Open(store.Config{Workspace: root, Env: map[string]string{}, Now: clock, IndexFactory: func(file string) (contextdb.Index, error) { return sqlite.Open(file) }})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	data := open()
	if _, err := data.CreateSession(ctx, contextdb.Record{"sessionId": "s-fixture", "agent": "proof", "project": "owned", "goal": "quality evidence"}); err != nil {
		t.Fatal(err)
	}
	if err := data.Close(); err != nil {
		t.Fatal(err)
	}
	owner := p.QualityService{Root: root, Evidence: diagnostics.QualityEvidence{Environment: []string{}, Now: clock}}
	options := p.QualityOptions{Mode: "quick", Profile: "minimal", Session: "s-fixture", Disabled: []string{"quality:build", "quality:types", "quality:release", "quality:git"}}
	result, err := owner.Run(ctx, options)
	if err != nil || !result.OK || result.VerificationEvidence == nil || !result.VerificationEvidence.Persisted || result.VerificationEvidence.EventID != "s-fixture#1" || result.VerificationEvidence.CheckpointID != "s-fixture#C1" || result.VerificationEvidence.CheckpointStatus != "done" {
		t.Fatal(result, err)
	}
	artifact := filepath.Join(root, filepath.FromSlash(result.VerificationEvidence.ArtifactPath))
	raw, err := os.ReadFile(artifact)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if json.Unmarshal(raw, &document) != nil || document["kind"] != "verification.quality-gate" || document["sessionId"] != "s-fixture" {
		t.Fatal("actual verification artifact missing", string(raw))
	}
	data = open()
	events, err := data.ReadSessionEvents(ctx, "s-fixture")
	if err != nil || len(events) != 1 || events[0]["kind"] != "verification.quality-gate" {
		t.Fatal(events, err)
	}
	checkpoints, err := data.ReadSessionCheckpoints(ctx, "s-fixture")
	if err != nil || len(checkpoints) != 1 || checkpoints[0]["status"] != "done" {
		t.Fatal(checkpoints, err)
	}
	if err := data.Close(); err != nil {
		t.Fatal(err)
	}
	options.Session = "s-missing"
	missing, err := owner.Run(ctx, options)
	if err != nil || missing.VerificationEvidence == nil || missing.VerificationEvidence.Persisted || missing.VerificationEvidence.Error == "" {
		t.Fatal("missing session became persisted success", missing, err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(missing.VerificationEvidence.ArtifactPath))); err != nil {
		t.Fatal("failed canonical delivery lost source-retained artifact", err)
	}
}
