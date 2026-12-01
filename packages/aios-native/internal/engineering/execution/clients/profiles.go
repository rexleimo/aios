package clients

import (
	"context"
	"fmt"
)

type CodexOutput struct {
	SchemaPath      string
	LastMessagePath string
	Color           string
}
type Profile struct {
	Mode, SystemText           string
	UnattendedArgs, ConfigArgs []string
	CodexOutput                CodexOutput
	TimeoutMS                  int
}
type InvocationPlan struct {
	Runner                                                                 string
	Args                                                                   []string
	FullPrompt                                                             string
	CodexConfigArgs, CodexUnattendedArgs, RoutedExtraArgs, StructuredFlags []string
}

// PlanInvocation preserves Team's original eight strategies. Permission and model
// defaults arrive from their canonical owners as explicit arguments.
func PlanInvocation(in Input, generation int) (InvocationPlan, bool, error) {
	if in.Profile == nil {
		return InvocationPlan{}, false, fmt.Errorf("an explicit Team invocation profile is required")
	}
	p := in.Profile
	if p.Mode != "team-one-shot" {
		return InvocationPlan{}, false, fmt.Errorf("unsupported invocation profile: %s", p.Mode)
	}
	full := in.Prompt
	if p.SystemText != "" {
		full = p.SystemText + "\n\n## New User Request\n" + in.Prompt
	}
	args := append([]string{}, in.ExtraArgs...)
	plan := InvocationPlan{Runner: "spawn"}
	switch in.Client {
	case "claude-code":
		args = append(args, p.UnattendedArgs...)
		args = append(args, "--print")
		if p.SystemText != "" {
			args = append(args, "--append-system-prompt", p.SystemText)
		}
		args = append(args, in.Prompt)
	case "gemini-cli":
		args = append(args, p.UnattendedArgs...)
		args = append(args, "-p", full)
	case "opencode-cli":
		args = append([]string{"run"}, StrictArgs(in.ExtraArgs, in.Caller.Env, generation)...)
		args = append(args, full)
	case "codex-cli":
		flags := []string{}
		if p.CodexOutput.SchemaPath != "" {
			flags = append(flags, "--output-schema", p.CodexOutput.SchemaPath)
		}
		if p.CodexOutput.LastMessagePath != "" {
			flags = append(flags, "--output-last-message", p.CodexOutput.LastMessagePath)
		}
		if p.CodexOutput.Color != "" {
			flags = append(flags, "--color", p.CodexOutput.Color)
		}
		args = []string{"exec"}
		args = append(args, p.UnattendedArgs...)
		args = append(args, p.ConfigArgs...)
		args = append(args, in.ExtraArgs...)
		args = append(args, flags...)
		args = append(args, "-")
		plan = InvocationPlan{Runner: "codex-exec", FullPrompt: full, CodexConfigArgs: append([]string{}, p.ConfigArgs...), CodexUnattendedArgs: append([]string{}, p.UnattendedArgs...), RoutedExtraArgs: append([]string{}, in.ExtraArgs...), StructuredFlags: flags}
	case "grok-build":
		args = append(args, p.UnattendedArgs...)
		args = append(args, "-p", full)
	case "pi-coding-agent":
		args = append(args, "-p", full)
	case "zcode-cli":
		args = append(args, "--mode", "yolo", "-p", full)
	case "qoder-cli":
		args = append(args, "--yolo", "-p", full)
	default:
		return InvocationPlan{}, false, nil
	}
	plan.Args = args
	return plan, true, nil
}
func (r Runner) invokeProfile(ctx context.Context, in Input) (Result, error) {
	generation := 2
	if in.Client == "opencode-cli" {
		cache := r.Generation
		if cache == nil {
			cache = &GenerationCache{}
		}
		generation = cache.Detect(ctx, r.Process, in.Caller)
	}
	plan, ok, err := PlanInvocation(in, generation)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{Output: in.Client + " is unsupported for Team one-shot execution.\n", ExitCode: 1}, nil
	}
	names := map[string]string{"claude-code": "claude", "gemini-cli": "gemini", "opencode-cli": "opencode", "codex-cli": "codex", "grok-build": "grok", "pi-coding-agent": "pi", "zcode-cli": "zcode", "qoder-cli": "qoder"}
	if plan.Runner == "codex-exec" {
		return r.invokeCodexProfile(ctx, in, plan)
	}
	var input *string
	result, err := r.Process.Capture(ctx, Invocation{Command: names[in.Client], Args: plan.Args, Input: input, Caller: in.Caller, MaxCaptureBytes: -1})
	result.ExecutedArgs = append([]string{}, plan.Args...)
	result.Attempts = 1
	return result, err
}
