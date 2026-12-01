// Package dispatch projects source-compatible dispatch artifacts and ContextDB records.
// Canonical ContextDB owns paths, storage and sequence allocation; this package owns
// only Team's record contents. Artifact projections never grant replay authority.
package dispatch

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const EventKind = "orchestration.dispatch-run"

type Input struct {
	Session, Artifact, AbsoluteArtifact string
	Report                              j.Value
	Now                                 time.Time
	ElapsedMS                           float64
}

func Stamp(now time.Time) string {
	return strings.ReplaceAll(now.UTC().Format("20060102T150405.000Z"), ".", "")
}
func Mode(run j.Value) string {
	mode := text16.TrimSpace(j.First(run.Get("mode"), j.Str("")).JSString())
	if mode == "" {
		return "dry-run"
	}
	return mode
}
func record(v j.Value) (map[string]any, error) {
	raw, err := v.MarshalJSON()
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = text16.Unmarshal(raw, &out)
	return out, err
}

// Build preserves the source's early-return eligibility rules. It does not touch
// disk; PersistEvidence owns the initial write and the two later partial effects.
func Build(in Input) (state.EvidenceInput, error) {
	run := in.Report.Get("dispatchRun")
	out := state.EvidenceInput{Session: in.Session}
	if !run.Truthy() {
		return out, nil
	}
	out.Mode = Mode(run)
	out.JobCount = len(array(run.Get("jobRuns")))
	if out.Mode != "live" && out.Mode != "dry-run" || out.Mode == "live" && out.JobCount == 0 || in.Session == "" {
		return out, nil
	}
	stamp := Stamp(in.Now)
	enriched, err := EnrichRun(run, in.Report.Get("dispatchPlan"), stamp)
	if err != nil {
		return out, err
	}
	payload, err := Artifact(in, enriched)
	if err != nil {
		return out, err
	}
	out.Payload, err = record(payload)
	if err != nil {
		return out, err
	}
	out.OK = run.Get("ok").Truthy()
	out.Artifact, out.AbsoluteArtifact, out.Stamp = in.Artifact, in.AbsoluteArtifact, stamp
	outcome, status, verification := "retry-needed", "blocked", "failed"
	if out.OK {
		outcome, status, verification = "success", "running", "partial"
	}
	out.EventAfterWrite = func() (map[string]any, error) {
		workRefs := j.Arr()
		for _, item := range array(in.Report.Get("workItems")) {
			ref, err := normalized(j.First(item.Get("itemId"), item.Get("id"), j.Str("")))
			if err != nil {
				return nil, err
			}
			if ref != "" {
				workRefs.Items = append(workRefs.Items, j.Str(ref))
			}
		}
		turn := j.Obj(j.Field("turnId", j.Str("dispatch:"+stamp+":summary")), j.Field("turnType", j.Str("verification")), j.Field("environment", j.Str("orchestrate")), j.Field("hindsightStatus", j.Str("evaluated")), j.Field("outcome", j.Str(outcome)))
		if len(workRefs.Items) > 0 {
			turn.Set("workItemRefs", workRefs)
		}
		if err := validateHeadline(run); err != nil {
			return nil, err
		}
		for _, name := range []string{"blueprint", "taskTitle"} {
			if err := in.Report.Get(name).CheckCoercion(); err != nil {
				return nil, err
			}
		}
		return record(j.Obj(j.Field("sessionId", j.Str(in.Session)), j.Field("role", j.Str("assistant")), j.Field("kind", j.Str(EventKind)), j.Field("text", j.Str(EventText(in.Report, in.Artifact))), j.Field("refs", j.Arr(j.Str(in.Artifact), j.Str("env:orchestrate"), j.Str("dispatch:"+stamp))), j.Field("turn", turn)))
	}
	elapsed := in.ElapsedMS
	if math.IsNaN(elapsed) || math.IsInf(elapsed, 0) {
		elapsed = 0
	}
	telemetry := map[string]any{"verification": map[string]any{"result": verification}, "retryCount": 0, "elapsedMs": math.Max(0, math.Floor(elapsed)), "cost": Cost(run.Get("cost"))}
	if !out.OK {
		category := "merge-gate-blocked"
		if out.Mode == "live" {
			category = "dispatch-runtime-blocked"
		}
		telemetry["failureCategory"] = category
	}
	out.Checkpoint = map[string]any{"sessionId": in.Session, "summary": CheckpointSummary(in.Report), "status": status, "artifacts": []string{in.Artifact}, "nextActions": NextActions(in.Report, in.Artifact), "telemetry": telemetry}
	// Sequence comes only from the actual successful canonical append operation.
	out.CheckpointForEvent = func(seq int) map[string]any {
		telemetry["verification"] = map[string]any{"result": verification, "evidence": fmt.Sprintf("event=%s#%d; artifact=%s", in.Session, seq, in.Artifact)}
		return out.Checkpoint
	}
	return out, nil
}

func Artifact(in Input, enriched j.Value) (j.Value, error) {
	telemetry, err := WithArtifact(in.Report.Get("workItemTelemetry"), in.Artifact, in.Now)
	if err != nil {
		return j.Value{}, err
	}
	result := j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("kind", j.Str(EventKind)), j.Field("sessionId", j.Str(in.Session)), j.Field("persistedAt", j.Str(in.Now.UTC().Format("2006-01-02T15:04:05.000Z"))), j.Field("dispatchRun", enriched), j.Field("workItemTelemetry", telemetry))
	for _, name := range []string{"blueprint", "taskTitle", "contextSummary"} {
		result.Set(name, in.Report.Get(name))
	}
	items := in.Report.Get("workItems")
	if items.Kind != j.Array {
		items = j.Arr()
	}
	clones := j.Arr()
	for _, item := range items.Items {
		clones.Items = append(clones.Items, spread(item))
	}
	result.Set("workItems", clones)
	for _, name := range []string{"learnEvalOverlay", "executorCapabilityManifest", "dispatchPlan", "dispatchInsights"} {
		result.Set(name, j.First(in.Report.Get(name), j.Value{Kind: j.Null}))
	}
	return result, nil
}
