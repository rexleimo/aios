package projection

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"math"
	"strings"
	"time"
)

func Insights(dispatch, run, telemetry, manifest, clarity p.Value, now time.Time) p.Value {
	signals, actions := p.Arr(), p.Arr()
	score := 100
	state := "clear"
	signal := func(id, severity, message string, n *int, evidence string) {
		v := object("id", id, "severity", severity, "message", message)
		if n != nil {
			v.Set("count", p.Num(float64(*n)))
		}
		if evidence != "" {
			v.Set("evidence", p.Str(evidence))
		}
		signals.Items = append(signals.Items, v)
		if severity == "block" {
			state = "blocked"
			score -= 40
		} else if severity == "warn" {
			if state != "blocked" {
				state = "attention"
			}
			score -= 15
		}
	}
	action := func(id, label, command string) {
		v := object("id", id, "label", label)
		if command != "" {
			v.Set("command", p.Str(command))
		}
		actions.Items = append(actions.Items, v)
	}
	blocked, retries := []string{}, []string{}
	for _, item := range telemetry.Get("items").Items {
		if strings.ToLower(text(item.Get("status"))) == "blocked" {
			blocked = append(blocked, text(item.Get("itemId")))
		}
		if strings.ToLower(text(item.Get("retryClass"))) == "same-hypothesis" {
			retries = append(retries, text(item.Get("itemId")))
		}
	}
	unknown := []string{}
	for _, key := range capabilityKeys {
		if strings.ToLower(text(manifest.Get("summary").Get(key))) == "unknown" {
			unknown = append(unknown, key)
		}
	}
	if n := len(dispatch.Get("jobs").Items); run.Nullish() && n > 0 {
		signal("dispatch.not-executed", "warn", "Dispatch plan exists but has not been executed yet.", &n, "")
		action("execute-dispatch", "Run orchestrate with --execute dry-run or --execute live.", "")
	}
	if len(blocked) > 0 || run.Get("ok").Kind == p.BoolKind && !run.Get("ok").Bool {
		n := max(len(blocked), 1)
		plural := "item"
		if n != 1 {
			plural += "s"
		}
		signal("work.blocked", "block", "Blocked dispatch work detected ("+p.Num(float64(n)).String()+" "+plural+").", &n, join(blocked[:min(3, len(blocked))], ", "))
		action("inspect-blockers", "Inspect blocked handoffs and resolve the first concrete blocker before rerunning.", "")
	}
	if n := len(retries); n > 0 {
		signal("retry.same-hypothesis", "warn", "Retry attempts repeated the same hypothesis.", &n, join(retries[:min(3, len(retries))], ", "))
		action("revise-before-retry", "Change the hypothesis or execution plan before retrying blocked jobs.", "")
	}
	if n := len(unknown); n > 0 {
		signal("capability.unknown", "warn", "Executor capability manifest has unknown surfaces: "+join(unknown, ", ")+".", &n, "")
		action("resolve-capabilities", "Run dry-run first or declare capability risk acceptance before live execution.", "")
	}
	if clarity.Get("needsHuman").Kind == p.BoolKind && clarity.Get("needsHuman").Bool {
		reasons := []string{}
		for _, raw := range clarity.Get("reasons").Items {
			if value := text(raw); value != "" {
				reasons = append(reasons, value)
			}
		}
		signal("clarity.human-gate", "block", fallbackText(clarity.Get("question"), "Clarity gate requires human review."), nil, join(reasons[:min(3, len(reasons))], "; "))
		label := "Review clarity-gate reasons and decide whether automation may continue."
		for _, raw := range clarity.Get("nextActions").Items {
			if value := text(raw); value != "" {
				label = value
				break
			}
		}
		action("review-clarity-gate", label, text(clarity.Get("resumeCommand")))
	}
	cost := run.Get("cost")
	tokens := count(cost.Get("totalTokens"))
	if tokens == 0 {
		tokens = count(cost.Get("inputTokens")) + count(cost.Get("outputTokens"))
	}
	if tokens >= 200000 {
		n := int(math.Min(tokens, float64(int(^uint(0)>>1))))
		signal("cost.high", "warn", "Dispatch token usage is high ("+p.Num(tokens).String()+" tokens).", &n, "")
		action("review-cost", "Review dispatch cost and consider smaller work-item batches.", "")
	}
	if run.Get("ok").Kind == p.BoolKind && run.Get("ok").Bool && len(signals.Items) == 0 {
		signal("dispatch.clear", "info", "Dispatch completed without blocking harness signals.", nil, "")
		action("run-learn-eval", "Run learn-eval to convert this dispatch evidence into trend recommendations.", "")
	}
	runtime := object("id", fallbackText(p.First(run.Get("runtime").Get("id"), manifest.Get("runtimeId")), "unknown"), "executionMode", fallbackText(p.First(run.Get("runtime").Get("executionMode"), manifest.Get("executionMode"), run.Get("mode")), "none"), "mode", fallbackText(p.First(run.Get("mode"), manifest.Get("executionMode")), "none"))
	return object("schemaVersion", 1, "generatedAt", stamp(now), "status", state, "score", max(0, min(100, score)), "runtime", runtime, "signals", signals, "suggestedActions", actions)
}
