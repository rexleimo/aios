package phase

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"strings"
	"testing"
)

func TestPhaseFinalizationRetainsSourceRolesFilesAndRawProjection(t *testing.T) {
	payload := p.Obj(p.Field("status", p.Str("completed")), p.Field("fromRole", p.Str("old")), p.Field("toRole", p.Str("old")), p.Field("taskTitle", p.Str("old")), p.Field("filesTouched", p.Arr(p.Str("src/a/file"))))
	in := Input{Plan: dag.Plan{Title: "synthetic", Context: "source context"}, Job: dag.Job{ID: "a", Type: "phase", Role: "implementer", Launch: dag.Launch{Executor: "fixture", Target: "next-phase", OutputType: "handoff"}}, Phase: dag.Phase{Editable: true, Prefixes: []string{"src/a"}}, RawJSON: &payload, OutputText: strings.Repeat("x", 9000), ElapsedMS: 2}
	run := Finalize(in)
	if run.Status != "completed" || run.Output.Payload == nil || run.Output.Payload.From != "implementer" || run.Output.Payload.Task != "synthetic" || run.Output.Payload.Context != "source context" {
		t.Fatal(run)
	}
	if len([]rune(run.Output.Raw)) != 8000 {
		t.Fatal("source completed raw output slice changed")
	}
	in.Phase.Editable = false
	blocked := Finalize(in)
	if blocked.Status != "blocked" || !strings.HasPrefix(blocked.Output.Error, "File policy violation:") {
		t.Fatal(blocked)
	}
}
func TestPhaseFinalizationTimeoutProjectionNeverBecomesReplayProof(t *testing.T) {
	payload := p.Obj(p.Field("status", p.Str("completed")), p.Field("fromRole", p.Str("planner")), p.Field("toRole", p.Str("complete")), p.Field("taskTitle", p.Str("synthetic")), p.Field("contextSummary", p.Str("legacy timeout projection")))
	in := Input{Job: dag.Job{ID: "a", Type: "phase"}, RawJSON: &payload, ExitCode: 1, Error: "fixture timed out", OutputText: "source last message", RawCommandOutput: "stderr diagnostics", Attempts: 2}
	if run := Finalize(in); run.Status != "completed" {
		t.Fatal("legacy timeout handoff projection changed", run)
	}
	in.Error = "fixture launch failed"
	run := Finalize(in)
	if run.Status != "blocked" || run.Output.Error != "fixture launch failed; stderr diagnostics" {
		t.Fatal(run)
	}
	in.ExitCode = 0
	in.RawJSON = nil
	run = Finalize(in)
	if run.Output.Error != "Failed to parse JSON handoff from subagent output" {
		t.Fatal(run)
	}
}
