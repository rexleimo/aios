package application

import (
	"encoding/json"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// LocalDryRun is the source's public local executor. Simulate remains the
// separately exported subagent simulation contract. Forward dependencies and
// historical seeds are intentionally ignored by this declared-order executor.
func LocalDryRun(plan dag.Plan, dispatch dag.Dispatch) ([]dag.Run, error) {
	runs, seen := []dag.Run{}, map[string]dag.Run{}
	for _, job := range dispatch.Jobs {
		dependencies := []dag.Run{}
		for _, id := range job.Depends {
			if run, ok := seen[id]; ok {
				dependencies = append(dependencies, run)
			}
		}
		executor, label := job.Launch.Executor, ""
		if executor == "" {
			if job.Type == "phase" {
				executor = dag.PhaseExecutor
			} else if job.Type == "merge-gate" {
				executor = dag.MergeExecutor
			}
		}
		switch executor {
		case "local-phase":
			label = "Local Phase Executor"
		case "local-control":
			label = "Local Control Executor"
		case "local-merge-gate":
			label = "Local Merge Gate Executor"
		default:
			return nil, fmt.Errorf("Unknown local dispatch executor: %s", executor)
		}
		expected := "phase"
		if executor == dag.MergeExecutor {
			expected = "merge-gate"
		}
		if job.Type != expected {
			return nil, fmt.Errorf("Local dispatch executor %s does not support job type: %s", executor, job.Type)
		}
		roleOK := job.Role == "planner" || job.Role == "implementer" || job.Role == "reviewer" || job.Role == "security-reviewer"
		if executor == dag.MergeExecutor {
			roleOK = job.Role == "merge-gate"
		}
		if !roleOK {
			return nil, fmt.Errorf("Local dispatch executor %s does not support role: %s", executor, job.Role)
		}
		run := dag.Run{ID: job.ID, Type: job.Type, Role: job.Role, Executor: executor, Label: label, Depends: append([]string{}, job.Depends...), Status: "simulated", ModelRouting: job.Launch.ModelRouting, Input: dag.InputSummary{Count: len(dependencies), Types: append([]string{}, job.Launch.Inputs...)}}
		if job.Type == "phase" {
			var phase *dag.Phase
			for n := range plan.Phases {
				if job.PhaseID != nil && plan.Phases[n].ID == *job.PhaseID {
					phase = &plan.Phases[n]
					break
				}
			}
			if phase == nil {
				return nil, fmt.Errorf("Unknown orchestration phase for job: %s", job.ID)
			}
			target := job.Launch.Target
			if target == "" {
				target = "next-phase"
			}
			handoff := dag.EmptyHandoff("completed", phase.Role, target, plan.Title, "Dry-run placeholder for "+job.ID+". "+phase.Responsibility)
			handoff.Findings = []string{"No model execution; synthetic output for " + job.ID + "."}
			handoff.Recommendations = []string{"Executor interface ready for " + job.Role + "."}
			run.Output = dag.Output{Type: job.Launch.OutputType, Payload: &handoff}
		} else {
			handoffs := []dag.Handoff{}
			for _, dependency := range dependencies {
				if dependency.Output.Payload != nil {
					handoffs = append(handoffs, *dependency.Output.Payload)
				}
			}
			merged, err := dag.MergeHandoffs(handoffs)
			if err != nil {
				return nil, err
			}
			status, verb := "completed", "passed"
			if !merged.OK {
				run.Status, status, verb = "blocked", "blocked", "blocked"
			}
			group := ""
			if job.Group != nil {
				group = *job.Group
			}
			handoff := dag.EmptyHandoff(status, "merge-gate", "complete", plan.Title, "Dry-run merge gate "+verb+" for "+group+".")
			handoff.Findings, handoff.Files, handoff.Recommendations = merged.Findings, merged.Files, merged.Recommendations
			run.Output = dag.Output{Type: job.Launch.OutputType, Payload: &handoff, MergeResult: map[string]any{"ok": merged.OK, "blockedCount": len(merged.Blocked), "conflictCount": len(merged.Conflicts), "touchedFiles": merged.Files}}
		}
		runs = append(runs, run)
		seen[job.ID] = run
	}
	return runs, nil
}

// SourceSimulation is the live runtime's explicit simulation branch. The older
// exported Simulate contract remains unchanged for callers using that projection.
func SourceSimulation(plan dag.Plan, dispatch dag.Dispatch) ([]dag.Run, error) {
	labels := map[string]string{}
	if dispatch.ExecutorDetails != nil {
		for _, raw := range *dispatch.ExecutorDetails {
			var row struct{ ID, Label string }
			if err := json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			labels[row.ID] = row.Label
		}
	}
	runs, seen := []dag.Run{}, map[string]dag.Run{}
	for _, job := range dispatch.Jobs {
		deps := []dag.Run{}
		for _, id := range job.Depends {
			if run, ok := seen[id]; ok {
				deps = append(deps, run)
			}
		}
		executor := text16.TrimSpace(job.Launch.Executor)
		if executor == "" {
			executor = "unknown"
		}
		label := labels[executor]
		if label == "" {
			label = executor
		}
		run := dag.Run{ID: job.ID, Type: job.Type, Role: job.Role, Executor: executor, Label: label, Depends: append([]string{}, job.Depends...), Status: "simulated", Input: dag.InputSummary{Count: len(deps), Types: append([]string{}, job.Launch.Inputs...)}}
		if job.Type == "phase" {
			var phase *dag.Phase
			for n := range plan.Phases {
				if job.PhaseID != nil && text16.TrimSpace(plan.Phases[n].ID) == text16.TrimSpace(*job.PhaseID) {
					phase = &plan.Phases[n]
					break
				}
			}
			if phase == nil {
				run.Status = "blocked"
				kind := job.Launch.OutputType
				if kind == "" {
					kind = "handoff"
				}
				run.Output = dag.Output{Type: kind, Error: "Unknown orchestration phase for job: " + job.ID}
				runs = append(runs, run)
				continue
			}
			target := job.Launch.Target
			if target == "" {
				target = "next-phase"
			}
			payload := dag.EmptyHandoff("completed", phase.Role, target, plan.Title, "Subagent runtime simulated output for "+job.ID+". "+phase.Responsibility)
			payload.Findings = []string{"Simulated subagent output for " + job.ID + "."}
			payload.Recommendations = []string{"Runtime path validated for " + job.Role + "."}
			kind := job.Launch.OutputType
			if kind == "" {
				kind = "handoff"
			}
			run.Output = dag.Output{Type: kind, Payload: &payload}
		} else if job.Type == "merge-gate" {
			handoffs := []dag.Handoff{}
			for _, dep := range deps {
				if dep.Output.Payload != nil {
					handoffs = append(handoffs, *dep.Output.Payload)
				}
			}
			merged, err := dag.MergeHandoffs(handoffs)
			if err != nil {
				return nil, err
			}
			status, verb := "completed", "passed"
			if !merged.OK {
				run.Status, status, verb = "blocked", "blocked", "blocked"
			}
			group := "null"
			if job.Group != nil {
				group = *job.Group
			}
			payload := dag.EmptyHandoff(status, "merge-gate", "complete", plan.Title, "Subagent merge gate "+verb+" for "+group+".")
			payload.Findings, payload.Files, payload.Recommendations = merged.Findings, merged.Files, merged.Recommendations
			kind := job.Launch.OutputType
			if kind == "" {
				kind = "merged-handoff"
			}
			run.Output = dag.Output{Type: kind, Payload: &payload, MergeResult: map[string]any{"ok": merged.OK, "blockedCount": len(merged.Blocked), "conflictCount": len(merged.Conflicts), "touchedFiles": merged.Files}}
		} else {
			run.Status = "blocked"
			kind := job.Launch.OutputType
			if kind == "" {
				kind = "unknown"
			}
			run.Output = dag.Output{Type: kind, Error: "Unsupported job type in subagent runtime simulation: " + job.Type}
		}
		runs = append(runs, run)
		seen[job.ID] = run
	}
	return runs, nil
}
