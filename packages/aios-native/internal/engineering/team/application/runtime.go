package application

import (
	"encoding/json"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// RuntimeView is the source manifest's presentation projection. It grants no
// launch permission, Provider activation or process ownership.
func RuntimeView(id, mode string) (map[string]any, error) {
	var label, description string
	requires := true
	switch id {
	case "local-dry-run":
		label = "Local Dry Run Runtime"
		description = "Executes a dispatch plan locally without invoking any model runtime."
		requires = false
		if mode != "dry-run" {
			return nil, fmt.Errorf("Dispatch runtime %s does not support execution mode: %s", id, mode)
		}
	case "subagent-runtime":
		label = "Subagent Runtime"
		description = "Runs orchestration phase jobs via external CLI subagents (codex/claude/gemini). Live execution is opt-in via AIOS_EXECUTE_LIVE=1 and requires AIOS_SUBAGENT_CLIENT."
		if mode != "live" {
			return nil, fmt.Errorf("Dispatch runtime %s does not support execution mode: %s", id, mode)
		}
	case "groupchat-runtime":
		label = "GroupChat Runtime"
		description = "Runs orchestration via round-based agent group chat with shared conversation history and re-plan support. Live execution is opt-in via AIOS_EXECUTE_LIVE=1."
		if mode != "live" {
			return nil, fmt.Errorf("Dispatch runtime %s does not support execution mode: %s", id, mode)
		}
	default:
		return nil, fmt.Errorf("Unknown dispatch runtime: %s", id)
	}
	return map[string]any{"id": id, "manifestVersion": 1, "label": label, "description": description, "requiresModel": requires, "executionMode": mode}, nil
}

func ConfigurePhaseExecutor(dispatch *dag.Dispatch, requested string) error {
	requested = text16.TrimSpace(requested)
	spec, err := j.Parse([]byte(executorManifest))
	if err != nil {
		return err
	}
	accepted := false
	for _, kind := range spec.Get("executors").Get(requested).Get("jobTypes").Items {
		accepted = accepted || kind.Text == "phase"
	}
	applied, reason, fallback := dag.PhaseExecutor, "default_phase_executor", false
	var rawRequested any
	if requested != "" {
		rawRequested = requested
		if accepted {
			applied = requested
			reason = "requested_phase_executor_override"
			if requested == dag.PhaseExecutor {
				reason = "requested_default_phase_executor"
			}
		} else {
			reason, fallback = "unsupported_phase_executor:"+requested, true
		}
	}
	requestedValue := j.Value{Kind: j.Null}
	if rawRequested != nil {
		requestedValue = j.Str(requested)
	}
	raw, err := j.Stringify(j.Obj(j.Field("requested_executor", requestedValue), j.Field("applied_executor", j.Str(applied)), j.Field("reason", j.Str(reason)), j.Field("fallback_applied", j.Bool(fallback))), 0)
	if err != nil {
		return err
	}
	dispatch.PhaseExecutor = raw
	note := ""
	if fallback {
		note = "Phase executor override \"" + requested + "\" is unsupported; fallback to \"" + applied + "\"."
	} else if requested != "" && requested != dag.PhaseExecutor {
		note = "Phase executor override applied: \"" + applied + "\"."
	}
	if note != "" {
		dispatch.Notes = append(append([]string{dispatch.Notes[0], note}, dispatch.Notes[1:]...), []string{}...)
	}
	for n, job := range dispatch.Jobs {
		if job.Type == "phase" {
			dispatch.Jobs[n].Launch.Executor = applied
		}
	}
	return nil
}

// ExecutorMetadata projects the unchanged source executor manifest in manifest
// order; report strings and historical executor labels confer no launch rights.
func ExecutorMetadata(jobs []dag.Job) ([]string, []json.RawMessage, error) {
	spec, err := j.Parse([]byte(executorManifest))
	if err != nil {
		return nil, nil, err
	}
	used := map[string]bool{}
	for _, job := range jobs {
		used[job.Launch.Executor] = true
	}
	ids, details := []string{}, []json.RawMessage{}
	for _, id := range spec.Get("executors").Keys() {
		if !used[id] {
			continue
		}
		source := spec.Get("executors").Get(id)
		value := j.Obj(j.Field("id", j.Str(id)), j.Field("manifestVersion", spec.Get("schemaVersion")))
		for _, key := range []string{"label", "description", "requiresModel", "executionModes", "jobTypes", "supportedRoles", "outputTypes", "concurrencyMode", "ownershipMode"} {
			value.Set(key, source.Get(key))
		}
		raw, err := j.Stringify(value, 0)
		if err != nil {
			return nil, nil, err
		}
		ids, details = append(ids, id), append(details, raw)
	}
	return ids, details, nil
}

const executorManifest = `{
  "schemaVersion": 1,
  "executors": {
    "local-phase": {
      "label": "Local Phase Executor",
      "description": "Local-only dry-run executor for orchestration phases that emits synthetic handoff payloads.",
      "requiresModel": false,
      "executionModes": ["dry-run"],
      "jobTypes": ["phase"],
      "supportedRoles": ["planner", "implementer", "reviewer", "security-reviewer"],
      "outputTypes": ["handoff"],
      "concurrencyMode": "parallel-safe",
      "ownershipMode": "handoff-only"
    },
    "local-control": {
      "label": "Local Control Executor",
      "description": "Control-path dry-run executor for policy-routed orchestration phases; behavior matches local-phase with explicit executor routing evidence.",
      "requiresModel": false,
      "executionModes": ["dry-run"],
      "jobTypes": ["phase"],
      "supportedRoles": ["planner", "implementer", "reviewer", "security-reviewer"],
      "outputTypes": ["handoff"],
      "concurrencyMode": "parallel-safe",
      "ownershipMode": "handoff-only"
    },
    "local-merge-gate": {
      "label": "Local Merge Gate Executor",
      "description": "Local-only dry-run executor for merge-gate validation across parallel handoffs.",
      "requiresModel": false,
      "executionModes": ["dry-run"],
      "jobTypes": ["merge-gate"],
      "supportedRoles": ["merge-gate"],
      "outputTypes": ["merged-handoff"],
      "concurrencyMode": "serial-only",
      "ownershipMode": "merge-only"
    },
    "gateway-phase": {
      "label": "Gateway Phase Executor",
      "description": "Drives the local LLM gateway over HTTP per phase (role-routed model, protocol translation, per-request timeout) instead of spawning cold CLI subprocesses. Spawn executor remains the fallback.",
      "requiresModel": true,
      "executionModes": ["live"],
      "jobTypes": ["phase"],
      "supportedRoles": ["planner", "implementer", "reviewer", "security-reviewer"],
      "outputTypes": ["handoff"],
      "concurrencyMode": "parallel-safe",
      "ownershipMode": "handoff-only"
    }
  }
}`
