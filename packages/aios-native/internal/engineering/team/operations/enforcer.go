package operations

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

const defaultNudge = "You appear to be idle. Review your current task and continue working."

func IdleConfig(options p.Value) (p.Value, error) {
	if options.Kind == p.NullKind {
		return p.Value{}, fmt.Errorf("Cannot read properties of null (reading 'checkIntervalSeconds')")
	}
	message := text(options.Get("nudgeMessage"))
	if message == "" {
		message = defaultNudge
	}
	return fields(
		p.Field("checkIntervalSeconds", p.Num(integer(options.Get("checkIntervalSeconds"), 30))),
		p.Field("idleThresholdSeconds", p.Num(integer(options.Get("idleThresholdSeconds"), 120))),
		p.Field("maxNudgeCount", p.Num(integer(options.Get("maxNudgeCount"), 3))),
		p.Field("nudgeMessage", p.Str(message)),
	), nil
}

// Idle signals are observations only. They confer no process ownership or
// permission to relaunch work. Unknown ages default to +Inf.
func IdleState(signals, config p.Value) (p.Value, error) {
	if signals.Nullish() || config.Kind == p.NullKind {
		return p.Value{}, fmt.Errorf("idle state requires non-null signals and config")
	}
	threshold := p.First(config.Get("idleThresholdSeconds"), p.Num(120))
	ages := []float64{}
	for _, key := range []string{"commitAgeMinutes", "fileActivityAgeMinutes", "logAgeMinutes"} {
		value := p.Coalesce(signals.Get(key), p.Num(math.Inf(1)))
		ages = append(ages, value.Number()*60000)
	}
	cpu := signals.Get("cpuState").Kind == p.StringKind && signals.Get("cpuState").Text == "active"
	limit := threshold.Number() * 1000
	idle := ages[0] >= limit && ages[1] >= limit && ages[2] >= limit && !cpu
	projectedSignals := fields(
		p.Field("commitAgeMs", p.Num(ages[0])),
		p.Field("fileAgeMs", p.Num(ages[1])),
		p.Field("logAgeMs", p.Num(ages[2])),
		p.Field("cpuActive", p.Bool(cpu)),
	)
	return fields(
		p.Field("isIdle", p.Bool(idle)),
		p.Field("idleSeconds", p.Num(math.Min(ages[0], math.Min(ages[1], ages[2]))/1000)),
		p.Field("thresholdSeconds", threshold),
		p.Field("signals", projectedSignals),
	), nil
}

func plusOne(value p.Value) p.Value {
	switch value.Kind {
	case p.StringKind, p.ObjectKind, p.ArrayKind:
		return p.Str(value.String() + "1")
	default:
		return p.Num(value.Number() + 1)
	}
}

func NudgeAction(idle, count, config p.Value) (p.Value, error) {
	if idle.Nullish() || config.Kind == p.NullKind {
		return p.Value{}, fmt.Errorf("nudge action requires non-null idle state and config")
	}
	if count.Kind == p.Missing {
		count = p.Num(0)
	}
	if !idle.Get("isIdle").Truthy() {
		return fields(p.Field("action", p.Str("none")), p.Field("reason", p.Str("agent is active")), p.Field("nudgeCount", count)), nil
	}
	max := p.First(config.Get("maxNudgeCount"), p.Num(3))
	seconds := p.FormatNumber(math.Floor(idle.Get("idleSeconds").Number() + 0.5))
	if count.Number() >= max.Number() {
		return fields(
			p.Field("action", p.Str("blocked")),
			p.Field("reason", p.Str(fmt.Sprintf("agent idle after %s nudges (max=%s), escalating to blocked", count.String(), max.String()))),
			p.Field("nudgeCount", count),
			p.Field("message", p.Str(fmt.Sprintf("Agent has been idle for %ss after %s nudges. Operator intervention required.", seconds, count.String()))),
		), nil
	}
	next := plusOne(count)
	message := p.First(config.Get("nudgeMessage"), p.Str(defaultNudge))
	return fields(
		p.Field("action", p.Str("nudge")),
		p.Field("reason", p.Str(fmt.Sprintf("agent idle for %ss (threshold=%ss), sending nudge %s/%s", seconds, idle.Get("thresholdSeconds").String(), next.String(), max.String()))),
		p.Field("nudgeCount", next),
		p.Field("message", message),
	), nil
}

type EnforcerEffects interface {
	Signals(context.Context, p.Value) (p.Value, error)
	Log(context.Context, string) error
	Telemetry(context.Context, p.Value) error
	Wait(context.Context, time.Duration) error
}

type EnforcerInput struct {
	Root    string
	Options p.Value
	Now     func() time.Time
}

// RunEnforcer owns only the source idle/nudge loop. Signal collection and
// telemetry keep their canonical owners; telemetry rejection is best effort.
func RunEnforcer(ctx context.Context, in EnforcerInput, effects EnforcerEffects) (p.Value, error) {
	if effects == nil {
		return p.Value{}, fmt.Errorf("canonical enforcer signal/log/wait bindings unavailable")
	}
	config, err := IdleConfig(in.Options)
	if err != nil {
		return p.Value{}, err
	}
	limit := integer(in.Options.Get("maxIterations"), 100)
	count := p.Num(integer(in.Options.Get("initialNudgeCount"), 0))
	session := text(in.Options.Get("sessionId"))
	now := in.Now
	if now == nil {
		now = time.Now
	}
	for iteration := float64(0); iteration < limit; iteration++ {
		if err := ctx.Err(); err != nil {
			return p.Value{}, err
		}
		signals, err := effects.Signals(ctx, fields(
			p.Field("rootDir", p.Str(in.Root)),
			p.Field("sessionId", p.Str(session)),
			p.Field("workspaceRoot", p.First(in.Options.Get("workspaceRoot"), p.Str(in.Root))),
		))
		if err != nil {
			return p.Value{}, err
		}
		idle, err := IdleState(signals, config)
		if err != nil {
			return p.Value{}, err
		}
		action, err := NudgeAction(idle, count, config)
		if err != nil {
			return p.Value{}, err
		}
		switch action.Get("action").Text {
		case "none":
			count = p.Num(0)
		case "nudge":
			count = action.Get("nudgeCount")
			for _, line := range []string{"[todo-enforcer] " + action.Get("reason").Text, "[todo-enforcer] nudge: " + action.Get("message").String()} {
				if err = effects.Log(ctx, line); err != nil {
					return p.Value{}, err
				}
			}
			root := in.Root
			if root == "" {
				root = "."
			}
			sid := session
			if sid == "" {
				sid = "default"
			}
			event := fields(
				p.Field("rootDir", p.Str(root)),
				p.Field("sessionId", p.Str(sid)),
				p.Field("role", p.Str("system")),
				p.Field("kind", p.Str("enforcer.nudge")),
				p.Field("turnId", p.Str("enforcer-"+strconv.FormatInt(now().UnixMilli(), 36))),
				p.Field("text", fields(
					p.Field("message", action.Get("message")),
					p.Field("nudgeCount", count),
					p.Field("idleSeconds", idle.Get("idleSeconds")),
				)),
			)
			_ = effects.Telemetry(ctx, event)
		case "blocked":
			for _, line := range []string{"[todo-enforcer] " + action.Get("reason").Text, "[todo-enforcer] BLOCKED: " + action.Get("message").Text} {
				if err = effects.Log(ctx, line); err != nil {
					return p.Value{}, err
				}
			}
			return fields(
				p.Field("exitCode", p.Num(2)),
				p.Field("action", p.Str("blocked")),
				p.Field("nudgeCount", count),
				p.Field("idleState", idle),
			), nil
		}
		// Source waits after every nonblocked iteration, including the final one.
		seconds := p.First(config.Get("checkIntervalSeconds"), p.Num(30)).Number()
		if err = effects.Wait(ctx, time.Duration(seconds*float64(time.Second))); err != nil {
			return p.Value{}, err
		}
	}
	return fields(p.Field("exitCode", p.Num(0)), p.Field("action", p.Str("completed")), p.Field("nudgeCount", count)), nil
}
