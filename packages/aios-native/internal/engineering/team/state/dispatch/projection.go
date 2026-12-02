// Package dispatch projects source-compatible dispatch artifacts and ContextDB records.
// Canonical ContextDB owns paths, storage and sequence allocation; this package owns
// only Team's record contents. Artifact projections never grant replay authority.
package dispatch

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

const EventKind = "orchestration.dispatch-run"

type Input struct {
	Session, Artifact, AbsoluteArtifact string
	Report                              p.Value
	Now                                 time.Time
	ElapsedMS                           float64
}

func Stamp(now time.Time) string {
	return strings.ReplaceAll(now.UTC().Format("20060102T150405.000Z"), ".", "")
}
func Mode(run p.Value) string {
	mode := strings.TrimSpace(p.First(run.Get("mode"), p.Str("")).String())
	if mode == "" {
		return "dry-run"
	}
	return mode
}
func record(v p.Value) (map[string]any, error) {
	raw, err := v.MarshalJSON()
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = json.Unmarshal(raw, &out)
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
		workRefs := p.Arr()
		for _, item := range array(in.Report.Get("workItems")) {
			ref, err := normalized(p.First(item.Get("itemId"), item.Get("id"), p.Str("")))
			if err != nil {
				return nil, err
			}
			if ref != "" {
				workRefs.Items = append(workRefs.Items, p.Str(ref))
			}
		}
		turn := p.Obj(p.Field("turnId", p.Str("dispatch:"+stamp+":summary")), p.Field("turnType", p.Str("verification")), p.Field("environment", p.Str("orchestrate")), p.Field("hindsightStatus", p.Str("evaluated")), p.Field("outcome", p.Str(outcome)))
		if len(workRefs.Items) > 0 {
			turn.Set("workItemRefs", workRefs)
		}
		if err := validateHeadline(run); err != nil {
			return nil, err
		}
		return record(p.Obj(p.Field("sessionId", p.Str(in.Session)), p.Field("role", p.Str("assistant")), p.Field("kind", p.Str(EventKind)), p.Field("text", p.Str(EventText(in.Report, in.Artifact))), p.Field("refs", p.Arr(p.Str(in.Artifact), p.Str("env:orchestrate"), p.Str("dispatch:"+stamp))), p.Field("turn", turn)))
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

func Artifact(in Input, enriched p.Value) (p.Value, error) {
	telemetry, err := WithArtifact(in.Report.Get("workItemTelemetry"), in.Artifact, in.Now)
	if err != nil {
		return p.Value{}, err
	}
	result := p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("kind", p.Str(EventKind)), p.Field("sessionId", p.Str(in.Session)), p.Field("persistedAt", p.Str(in.Now.UTC().Format("2006-01-02T15:04:05.000Z"))), p.Field("dispatchRun", enriched), p.Field("workItemTelemetry", telemetry))
	for _, name := range []string{"blueprint", "taskTitle", "contextSummary"} {
		result.Set(name, in.Report.Get(name))
	}
	items := in.Report.Get("workItems")
	if items.Kind != p.ArrayKind {
		items = p.Arr()
	}
	clones := p.Arr()
	for _, item := range items.Items {
		clones.Items = append(clones.Items, spread(item))
	}
	result.Set("workItems", clones)
	for _, name := range []string{"learnEvalOverlay", "executorCapabilityManifest", "dispatchPlan", "dispatchInsights"} {
		result.Set(name, p.First(in.Report.Get(name), p.Null()))
	}
	return result, nil
}
