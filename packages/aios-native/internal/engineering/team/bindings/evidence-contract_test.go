package bindings

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state/dispatch"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type evidenceOrder struct {
	port  DispatchEvidence
	t     *testing.T
	order []string
	file  string
}

func (e *evidenceOrder) Write(file string, value any) error {
	step := "artifact"
	if len(e.order) > 0 {
		step = "rewrite"
	}
	e.order = append(e.order, step)
	return (state.FileEvidenceWriter{}).Write(file, value)
}
func (e *evidenceOrder) Event(ctx context.Context, input map[string]any) (int, error) {
	if _, err := os.Stat(e.file); err != nil {
		e.t.Fatal("canonical event preceded artifact", err)
	}
	e.order = append(e.order, "event")
	return e.port.Event(ctx, input)
}
func (e *evidenceOrder) Checkpoint(ctx context.Context, input map[string]any) (int, error) {
	rows := evidenceLines(e.t, e.port.Data.SessionPaths("dry-evidence").Events)
	if len(rows) != 1 {
		e.t.Fatal("canonical checkpoint preceded event", rows)
	}
	e.order = append(e.order, "checkpoint")
	return e.port.Checkpoint(ctx, input)
}

func TestDispatchEvidenceDryRunContractAndWriteOrder(t *testing.T) {
	root, installation := fixture(t)
	ctx := context.Background()
	_, owner, _, err := NewExecution(root, installation, execution.LaunchContext{CWD: root, Env: os.Environ()}, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err = owner.Open(); err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	_, err = owner.Data.CreateSession(ctx, contextdb.Record{"sessionId": "dry-evidence", "agent": "fixture", "project": "synthetic", "goal": "dry-run evidence order"})
	if err != nil {
		t.Fatal(err)
	}
	report := evidenceReport()
	report["dispatchRun"].(map[string]any)["mode"] = "dry-run"
	raw, err := text16.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	value, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 28, 4, 30, 0, 0, time.UTC)
	absolute := filepath.Join(owner.Data.SessionPaths("dry-evidence").Dir, "artifacts", "dispatch-run-"+dispatch.Stamp(now)+".json")
	relative, err := filepath.Rel(root, absolute)
	if err != nil {
		t.Fatal(err)
	}
	in, err := dispatch.Build(dispatch.Input{Session: "dry-evidence", Artifact: filepath.ToSlash(relative), AbsoluteArtifact: absolute, Report: value, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	observed := &evidenceOrder{port: DispatchEvidence{Data: owner.Data}, t: t, file: absolute}
	result, err := state.PersistEvidence(ctx, in, observed, observed)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(observed.order, []string{"artifact", "event", "checkpoint", "rewrite"}) {
		t.Fatal(observed.order)
	}
	if !result.Persisted || result.EventID != "dry-evidence#1" || result.CheckpointID != "dry-evidence#C1" {
		t.Fatal(result)
	}
	payload := readEvidenceObject(t, absolute)
	checkpoints := evidenceLines(t, owner.Data.SessionPaths("dry-evidence").Checkpoints)
	if payload["dispatchEvidence"].(map[string]any)["checkpointId"] != result.CheckpointID || checkpoints[0]["telemetry"].(map[string]any)["failureCategory"] != "merge-gate-blocked" {
		t.Fatal(payload, checkpoints)
	}
	t.Logf("observed.order=%v actual artifact/event/checkpoint linkage=%s/%s", observed.order, result.EventID, result.CheckpointID)
}
