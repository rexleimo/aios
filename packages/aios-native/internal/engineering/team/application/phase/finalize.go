// Package phase owns source phase output projections, never process authority.
package phase

import (
	"encoding/json"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
)

type Input struct {
	Plan                    dag.Plan        `json:"plan"`
	Job                     dag.Job         `json:"job"`
	Phase                   dag.Phase       `json:"phase"`
	Dependencies            []dag.Run       `json:"dependencyRuns"`
	ExecutorLabel           string          `json:"executorLabel"`
	Client                  string          `json:"clientId"`
	ExecutionClient         string          `json:"executionClientId"`
	ExitCode                int             `json:"exitCode"`
	Error                   string          `json:"error"`
	Attempts                int             `json:"attempts"`
	ElapsedMS               int64           `json:"elapsedMs"`
	RawJSON                 *j.Value        `json:"rawJson"`
	OutputText              string          `json:"outputText"`
	RawCommandOutput        string          `json:"rawCommandOutput"`
	CompactOutputText       *string         `json:"compactOutputText"`
	CompactRawCommandOutput *string         `json:"compactRawCommandOutput"`
	Cost                    json.RawMessage `json:"cost"`
}

func slice(text string, limit int, marker bool) string {
	units := text16.Units(text)
	if len(units) <= limit {
		return text
	}
	text = text16.FromUnits(units[:limit])
	if marker {
		text += "\n...[truncated]"
	}
	return text
}
func failureReason(base string, exit int, raw string) string {
	base = text16.TrimSpace(base)
	fallback := fmt.Sprintf("exit=%d", exit)
	first := ""
	for _, line := range strings.Split(text16.TrimSpace(raw), "\n") {
		if first = text16.TrimSpace(line); first != "" {
			break
		}
	}
	if first == "" {
		if base != "" {
			return base
		}
		return fallback
	}
	if base != "" && base != fallback {
		return base + "; " + first
	}
	return fallback + "; " + first
}
func baseRun(in Input) dag.Run {
	executor := text16.TrimSpace(in.Job.Launch.Executor)
	if executor == "" {
		executor = "unknown"
	}
	inputs := append([]string{}, in.Job.Launch.Inputs...)
	run := dag.Run{ID: in.Job.ID, Type: in.Job.Type, Role: in.Job.Role, Executor: executor, Label: in.ExecutorLabel, Depends: append([]string{}, in.Job.Depends...), Input: dag.InputSummary{Count: len(in.Dependencies), Types: inputs}, ModelRouting: in.Job.Launch.ModelRouting, Cost: in.Cost}
	if in.ElapsedMS >= 0 {
		elapsed := in.ElapsedMS
		run.Elapsed = &elapsed
	}
	if in.Attempts > 0 {
		attempts := in.Attempts
		run.Attempts = &attempts
	}
	return run
}
func blocked(in Input, reason, raw string) dag.Run {
	run := baseRun(in)
	run.Status = "blocked"
	output := in.Job.Launch.OutputType
	if output == "" {
		output = "unknown"
	}
	run.Output = dag.Output{Type: output, Error: text16.TrimSpace(reason)}
	if run.Output.Error == "" {
		run.Output.Error = "blocked"
	}
	if text16.TrimSpace(raw) != "" {
		run.Output.Raw = slice(raw, 8000, true)
	}
	return run
}

// Finalize preserves the legacy timeout/last-message presentation independently
// from cleanup/replay gates. This pure operation never launches, retries, signals,
// ingests Provider evidence or grants a live-owner cleanup permit.
func Finalize(in Input) dag.Run {
	compactRaw, compactOutput := in.RawCommandOutput, in.OutputText
	if in.CompactRawCommandOutput != nil {
		compactRaw = *in.CompactRawCommandOutput
	}
	if in.CompactOutputText != nil {
		compactOutput = *in.CompactOutputText
	}
	present := in.RawJSON != nil && in.RawJSON.Truthy()
	allowTimeout := in.ExitCode != 0 && strings.Contains(strings.ToLower(in.Error), "timed out") && present
	if in.ExitCode != 0 && !allowTimeout {
		attempts := max(1, in.Attempts)
		base := in.Error
		if base == "" {
			base = fmt.Sprintf("exit=%d", in.ExitCode)
			if attempts > 1 {
				base += fmt.Sprintf(" after %d attempts", attempts)
			}
		}
		in.Attempts = attempts
		return blocked(in, failureReason(base, in.ExitCode, in.RawCommandOutput), compactRaw)
	}
	if !present {
		return blocked(in, "Failed to parse JSON handoff from subagent output", compactRaw)
	}
	payload := dag.NormalizeHandoff(*in.RawJSON)
	if role := text16.TrimSpace(in.Job.Role); role != "" {
		payload.From = role
	}
	if target := text16.TrimSpace(in.Job.Launch.Target); target != "" {
		payload.To = target
	}
	if title := text16.TrimSpace(in.Plan.Title); title != "" {
		payload.Task = title
	}
	if payload.Context == "" {
		payload.Context = text16.TrimSpace(in.Plan.Context)
		if payload.Context == "" {
			payload.Context = text16.TrimSpace(in.Phase.Responsibility)
		}
		if payload.Context == "" {
			payload.Context = "context missing"
		}
	}
	missing := []string{}
	for _, field := range []struct{ name, value string }{{"fromRole", payload.From}, {"toRole", payload.To}, {"taskTitle", payload.Task}, {"contextSummary", payload.Context}} {
		if field.value == "" {
			missing = append(missing, field.name+" is required")
		}
	}
	if len(missing) > 0 {
		return blocked(in, "Invalid handoff payload: "+strings.Join(missing, "; "), compactOutput)
	}
	policy := dag.FilePolicy(payload, in.Phase, in.Job)
	if !policy.OK {
		count := min(3, len(policy.Violations))
		reason := "File policy violation: " + strings.Join(policy.Violations[:count], "; ")
		if len(policy.Violations) > count {
			reason += fmt.Sprintf("; +%d more", len(policy.Violations)-count)
		}
		return blocked(in, reason, compactOutput)
	}
	run := baseRun(in)
	run.Status = "completed"
	if payload.Status == "blocked" || payload.Status == "needs-input" {
		run.Status = "blocked"
	}
	if in.ExecutionClient != "" && in.ExecutionClient != in.Client {
		run.RoutedClient = in.ExecutionClient
	}
	output := in.Job.Launch.OutputType
	if output == "" {
		output = "handoff"
	}
	run.Output = dag.Output{Type: output, Payload: &payload, Raw: slice(compactOutput, 8000, false), RawPresent: true}
	return run
}
