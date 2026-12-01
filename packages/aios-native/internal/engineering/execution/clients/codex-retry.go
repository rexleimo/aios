package clients

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"math"
	"strconv"
	"strings"
	"time"
)

func positiveSetting(raw string, def float64) float64 {
	s := text16.TrimSpace(raw)
	n := 0
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		n++
	}
	start := n
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	if n == start {
		return def
	}
	v, e := strconv.ParseFloat(s[:n], 64)
	if e != nil || math.IsInf(v, 0) || v < 1 {
		return def
	}
	return v
}
func unsupportedFlag(text string, flags []string) bool {
	text = text16.RootLower(text)
	for _, f := range flags {
		for _, needle := range []string{"unexpected argument '" + f + "'", "unexpected argument \"" + f + "\"", "unknown option '" + f + "'", "unknown option \"" + f + "\"", "unknown option " + f} {
			if strings.Contains(text, needle) {
				return true
			}
		}
	}
	return false
}
func (r Runner) codexAttempt(ctx context.Context, in Input, plan InvocationPlan, args []string) (Result, error) {
	max := positiveSetting(Env(in.Caller.Env, "AIOS_SUBAGENT_UPSTREAM_MAX_ATTEMPTS"), 2)
	base := positiveSetting(Env(in.Caller.Env, "AIOS_SUBAGENT_UPSTREAM_BACKOFF_MS"), 1200)
	var result Result
	for attempt := 1; float64(attempt) <= max; attempt++ {
		callCtx := ctx
		cancel := func() {}
		if in.Profile.TimeoutMS > 0 {
			callCtx, cancel = context.WithTimeout(ctx, time.Duration(in.Profile.TimeoutMS)*time.Millisecond)
		}
		next, e := r.Process.Capture(callCtx, Invocation{Command: "codex", Args: args, Input: &plan.FullPrompt, Caller: in.Caller, MaxCaptureBytes: -1})
		cancel()
		next.ExecutedArgs = append([]string{}, args...)
		next.Attempts = attempt
		result = next
		combined := text16.RootLower(next.ProtocolOutput + "\n" + next.Diagnostics)
		if e != nil || next.StartFailure != nil || next.ExitCode == 0 || float64(attempt) >= max || (!strings.Contains(combined, "upstream_error") && !strings.Contains(combined, "server_error")) {
			return next, e
		}
		if next.Capture != nil {
			if e = next.Capture.Close(); e != nil {
				return next, e
			}
		}
		delay := math.Max(1, math.Floor(base*math.Pow(2, float64(attempt-1))))
		if delay > 2147483647 {
			delay = 1
		}
		timer := time.NewTimer(time.Duration(delay) * time.Millisecond)
		select {
		case <-timer.C:
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return next, ctx.Err()
		}
	}
	return result, nil
}
func (r Runner) invokeCodexProfile(ctx context.Context, in Input, plan InvocationPlan) (Result, error) {
	result, e := r.codexAttempt(ctx, in, plan, plan.Args)
	if e != nil || result.StartFailure != nil || result.ExitCode == 0 || len(plan.StructuredFlags) == 0 {
		return result, e
	}
	text := text16.RootLower(result.ProtocolOutput + "\n" + result.Diagnostics)
	if !unsupportedFlag(text, []string{"--output-schema", "--output-last-message", "--color"}) && !strings.Contains(text, "invalid_json_schema") && !strings.Contains(text, "text.format.schema") {
		return result, nil
	}
	if result.Capture != nil {
		if e = result.Capture.Close(); e != nil {
			return result, e
		}
	}
	args := []string{"exec"}
	args = append(args, plan.CodexUnattendedArgs...)
	args = append(args, plan.CodexConfigArgs...)
	args = append(args, plan.RoutedExtraArgs...)
	if in.Profile.CodexOutput.LastMessagePath != "" {
		args = append(args, "--output-last-message", in.Profile.CodexOutput.LastMessagePath)
	}
	if in.Profile.CodexOutput.Color != "" {
		args = append(args, "--color", in.Profile.CodexOutput.Color)
	}
	args = append(args, "-")
	result, e = r.codexAttempt(ctx, in, plan, args)
	if e != nil || result.StartFailure != nil || result.ExitCode == 0 || !unsupportedFlag(result.ProtocolOutput+"\n"+result.Diagnostics, []string{"--output-last-message", "--color"}) {
		return result, e
	}
	if result.Capture != nil {
		if e = result.Capture.Close(); e != nil {
			return result, e
		}
	}
	args = []string{"exec"}
	args = append(args, plan.CodexUnattendedArgs...)
	args = append(args, plan.CodexConfigArgs...)
	args = append(args, plan.RoutedExtraArgs...)
	args = append(args, "-")
	return r.codexAttempt(ctx, in, plan, args)
}
