package application

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
	"time"
)

func (a Application) Work(ctx context.Context, o Options, env map[string]string) (Result, error) {
	o, err := NormalizeWork(o, env)
	if err != nil {
		return Result{}, err
	}
	o.WorkCommand = true
	return a.Orchestrate(ctx, o)
}
func (a Application) Orchestrate(ctx context.Context, o Options) (Result, error) {
	o, err := normalize(o)
	if err != nil {
		return Result{}, err
	}
	// Every session/context/replay/live path needs the canonical owner. An absent
	// dependency is an infrastructure failure, never a fabricated ready:true gate.
	needsHost := o.Session != "" || o.Resume != "" || o.Retry || o.Mode == "live" || o.Preflight == "auto"
	if needsHost && a.Host == nil {
		return Result{}, errors.New("canonical workflow/context host port unavailable")
	}
	p, err := dag.Blueprint(dag.BlueprintJSON, o.Blueprint, o.Task, o.Context, o.WorkItems)
	if err != nil {
		return Result{}, err
	}
	p.Serial = o.Serial
	prepared := Preparation{Options: o, Plan: p}
	if a.Host != nil {
		prepared, err = a.Host.Prepare(ctx, o)
		if err != nil {
			return Result{}, err
		}
		if prepared.Guard != nil {
			return *prepared.Guard, nil
		}
		p = prepared.Plan
		o = prepared.Options
	}
	var d dag.Dispatch
	if prepared.Dispatch != nil {
		d = *prepared.Dispatch
	} else if o.Dispatch == "local" {
		d, err = dag.LocalPlan(p)
	}
	if err != nil {
		return Result{}, err
	}
	executorIDs, executorDetails, err := ExecutorMetadata(d.Jobs)
	if err != nil {
		return Result{}, err
	}
	if d.Executors == nil {
		d.Executors = &executorIDs
	}
	if d.ExecutorDetails == nil {
		d.ExecutorDetails = &executorDetails
	}
	if o.Mode == "live" && prepared.Readiness == "blocked" && !o.Force {
		report := baseReport(p, d, prepared)
		report["schemaVersion"], report["generatedAt"], report["kind"], report["sessionId"], report["executionMode"], report["message"] = 1, time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), "guardrail.preflight-readiness", o.Session, "live", "[guard] refusing live execution: preflight readiness is blocked."
		actions := []string{}
		if raw, err := text16.Marshal(prepared.Projection["readiness"]); err == nil {
			if v, err := j.Parse(raw); err == nil {
				for _, action := range v.Get("nextActions").Items {
					actions = append(actions, action.JSString())
				}
			}
		}
		report["suggestedCommands"] = actions
		if o.Format != "json" {
			if warnings, ok := a.Host.(WarningPort); ok {
				reasons := []string{}
				if raw, err := text16.Marshal(prepared.Projection["readiness"]); err == nil {
					if value, err := j.Parse(raw); err == nil {
						for _, reason := range value.Get("blockedReasons").Items {
							reasons = append(reasons, reason.JSString())
						}
					}
				}
				detail := strings.Join(reasons, ", ")
				if detail == "" {
					detail = "unknown reason"
				}
				if err := warnings.Warn(ctx, report["message"].(string)+" "+detail); err != nil {
					return Result{}, err
				}
			}
		}
		return Result{1, report}, nil
	}
	if o.Mode == "live" {
		if err = a.Host.Authorize(ctx, prepared); err != nil {
			return Result{}, err
		}
		if a.Phases == nil && a.Runtime == nil && prepared.RuntimeError == "" && !prepared.Simulated {
			return Result{}, errors.New("accepted Team profile ExecutionPort unavailable")
		}
	}
	var runs []dag.Run
	if observer, ok := a.Host.(ObservationPort); ok && o.Mode != "none" {
		if err := observer.BeginExecution(ctx, prepared); err != nil {
			return Result{}, err
		}
	}
	var dispatchErr error
	var runtimeProjection map[string]any
	switch o.Mode {
	case "dry-run":
		runs, dispatchErr = LocalDryRun(p, d)
	case "live":
		if prepared.RuntimeError != "" {
			runs = []dag.Run{}
		} else if prepared.Simulated {
			runs, dispatchErr = SourceSimulation(p, d)
		} else if a.Runtime != nil {
			runs, runtimeProjection, dispatchErr = a.Runtime.ExecuteDispatch(ctx, p, d, o.Concurrency)
		} else {
			runs, dispatchErr = (dag.Scheduler{Phases: a.Phases, Snapshots: a.Snapshots}).Run(ctx, p, d, o.Concurrency)
		}
	}
	var lifecycle any
	if a.Host != nil {
		lifecycle, err = a.Host.Finalize(ctx, prepared, runs, dispatchErr)
		if err != nil {
			return Result{}, err
		}
	}
	if dispatchErr != nil {
		return Result{}, dispatchErr
	}
	report := baseReport(p, d, prepared)
	report["contextLifecycle"] = lifecycle
	report["dispatchRun"] = nil
	if o.Mode != "none" {
		id := "local-dry-run"
		if o.Mode == "live" {
			id = "subagent-runtime"
		}
		ok := prepared.RuntimeError == ""
		for _, r := range runs {
			ok = ok && r.Status != "blocked"
		}
		runtime, err := RuntimeView(id, o.Mode)
		if err != nil {
			return Result{}, err
		}
		executors, details := []string{}, []json.RawMessage{}
		if d.Executors != nil {
			executors = append(executors, (*d.Executors)...)
		}
		if d.ExecutorDetails != nil {
			details = append(details, (*d.ExecutorDetails)...)
		}
		outputs := []map[string]any{}
		for _, run := range runs {
			if run.Type == "phase" || run.Output.Type == "merged-handoff" {
				outputType := run.Output.Type
				if outputType == "" {
					outputType = "unknown"
				}
				outputs = append(outputs, map[string]any{"jobId": run.ID, "outputType": outputType})
			}
		}
		report["dispatchRun"] = map[string]any{"mode": o.Mode, "ok": ok, "jobRuns": runs, "runtime": runtime, "executorRegistry": executors, "executorDetails": details, "finalOutputs": outputs}
		if prepared.RuntimeError != "" {
			report["dispatchRun"].(map[string]any)["error"] = prepared.RuntimeError
		}
		if runtimeProjection != nil {
			report["dispatchRun"] = runtimeProjection
		}
	}
	for _, key := range []string{"learnEvalOverlay", "dispatchPolicy", "dispatchPreflight", "effectiveDispatchPolicy", "readiness", "retryReplay", "dispatchPlan"} {
		if value, exists := prepared.Projection[key]; exists {
			report[key] = value
		}
	}
	if projector, ok := a.Host.(ReportPort); ok {
		if err := projector.ProjectReport(ctx, prepared, report); err != nil {
			return Result{}, err
		}
	}
	if a.Evidence != nil && report["dispatchRun"] != nil {
		if err = a.Evidence.Persist(ctx, o, report); err != nil {
			return Result{}, err
		}
	}
	// Source exit zero describes a produced report, including blocked job results.
	return Result{0, report}, nil
}

func baseReport(plan dag.Plan, dispatch dag.Dispatch, prepared Preparation) map[string]any {
	// The source rebuilds its report without the runtime-only context delivery.
	// Executable text remains on the runtime plan and never enters this report.
	report := map[string]any{
		"blueprint": plan.Blueprint, "description": plan.Description,
		"taskTitle": plan.Title, "contextSummary": plan.Context,
		"workItems": plan.WorkItems, "phases": plan.Phases,
	}
	for _, key := range []string{"learnEvalOverlay", "dispatchEvidence", "dispatchPolicy", "dispatchPreflight", "effectiveDispatchPolicy", "readiness", "executorCapabilityManifest", "dispatchRun"} {
		report[key] = nil
	}
	report["dispatchPlan"], report["contextLifecycle"] = nil, prepared.Context
	if prepared.Options.Dispatch == "local" {
		report["dispatchPlan"] = dispatch
	}
	for _, key := range []string{"learnEvalOverlay", "dispatchPolicy", "dispatchPreflight", "effectiveDispatchPolicy", "readiness", "retryReplay", "dispatchPlan"} {
		if value, exists := prepared.Projection[key]; exists {
			report[key] = value
		}
	}
	return report
}
func Simulate(p dag.Plan, d dag.Dispatch) []dag.Run {
	out := []dag.Run{}
	seen := map[string]dag.Run{}
	for _, j := range d.Jobs {
		deps := []dag.Run{}
		for _, id := range j.Depends {
			if r, ok := seen[id]; ok {
				deps = append(deps, r)
			}
		}
		var r dag.Run
		if j.Type == "phase" {
			var phase *dag.Phase
			for n := range p.Phases {
				if j.PhaseID != nil && p.Phases[n].ID == *j.PhaseID {
					phase = &p.Phases[n]
					break
				}
			}
			if phase == nil {
				r = dag.Blocked(j, deps, "Unknown orchestration phase for job: "+j.ID)
			} else {
				h := dag.EmptyHandoff("completed", j.Role, j.Launch.Target, p.Title, "Subagent runtime simulated output for "+j.ID+". "+phase.Responsibility)
				h.Findings = []string{"Simulated subagent output for " + j.ID + "."}
				h.Recommendations = []string{"Runtime path validated for " + j.Role + "."}
				r = dag.Run{ID: j.ID, Type: j.Type, Role: j.Role, Executor: j.Launch.Executor, Label: j.Launch.Executor, Depends: j.Depends, Status: "simulated", Input: dag.InputSummary{Count: len(deps), Types: j.Launch.Inputs}, Output: dag.Output{Type: j.Launch.OutputType, Payload: &h}}
			}
		} else if j.Type == "merge-gate" {
			r = dag.Merge(p, j, deps)
			if r.Status == "completed" {
				r.Status = "simulated"
				r.Output.Payload.To = "complete"
				group := ""
				if j.Group != nil {
					group = *j.Group
				}
				r.Output.Payload.Context = "Subagent merge gate passed for " + group + "."
			}
		} else {
			r = dag.Blocked(j, deps, "Unsupported job type in subagent runtime simulation: "+j.Type)
		}
		out = append(out, r)
		seen[j.ID] = r
	}
	return out
}
