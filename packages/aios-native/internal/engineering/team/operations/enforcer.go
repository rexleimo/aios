package operations

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

const defaultNudge = "You appear to be idle. Review your current task and continue working."

func IdleConfig(options j.Value) (j.Value, error) {
	if options.Kind == j.Null {
		return j.Value{}, fmt.Errorf("Cannot read properties of null (reading 'checkIntervalSeconds')")
	}
	for _, key := range []string{"checkIntervalSeconds", "idleThresholdSeconds", "maxNudgeCount", "nudgeMessage", "maxIterations", "initialNudgeCount", "sessionId"} {
		if err := options.Get(key).CheckCoercion(); err != nil {
			return j.Value{}, err
		}
	}
	message := text(options.Get("nudgeMessage"))
	if message == "" {
		message = defaultNudge
	}
	return fields(j.Field("checkIntervalSeconds", j.Num(integer(options.Get("checkIntervalSeconds"), 30))), j.Field("idleThresholdSeconds", j.Num(integer(options.Get("idleThresholdSeconds"), 120))), j.Field("maxNudgeCount", j.Num(integer(options.Get("maxNudgeCount"), 3))), j.Field("nudgeMessage", j.Str(message))), nil
}

// Idle signals are observations only. They confer no process ownership or
// permission to relaunch work. Unknown ages retain JavaScript's Infinity rules.
func IdleState(signals, config j.Value) (j.Value, error) {
	if signals.Nullish() || config.Kind == j.Null {
		return j.Value{}, fmt.Errorf("idle state requires non-null signals and config")
	}
	threshold := j.First(config.Get("idleThresholdSeconds"), j.Num(120))
	if err := threshold.CheckCoercion(); err != nil {
		return j.Value{}, err
	}
	ages := []float64{}
	for _, key := range []string{"commitAgeMinutes", "fileActivityAgeMinutes", "logAgeMinutes"} {
		value := j.Coalesce(signals.Get(key), j.Num(math.Inf(1)))
		if err := value.CheckCoercion(); err != nil {
			return j.Value{}, err
		}
		ages = append(ages, value.JSNumber()*60000)
	}
	cpu := signals.Get("cpuState").Kind == j.String && signals.Get("cpuState").Text == "active"
	limit := threshold.JSNumber() * 1000
	idle := ages[0] >= limit && ages[1] >= limit && ages[2] >= limit && !cpu
	projectedSignals := fields(j.Field("commitAgeMs", j.Num(ages[0])), j.Field("fileAgeMs", j.Num(ages[1])), j.Field("logAgeMs", j.Num(ages[2])), j.Field("cpuActive", j.Bool(cpu)))
	return fields(j.Field("isIdle", j.Bool(idle)), j.Field("idleSeconds", j.Num(math.Min(ages[0], math.Min(ages[1], ages[2]))/1000)), j.Field("thresholdSeconds", threshold), j.Field("signals", projectedSignals)), nil
}

func plusOne(value j.Value) j.Value {
	switch value.Kind {
	case j.String, j.Object, j.Array:
		return j.Str(value.JSString() + "1")
	default:
		return j.Num(value.JSNumber() + 1)
	}
}
func NudgeAction(idle, count, config j.Value) (j.Value, error) {
	if idle.Nullish() || config.Kind == j.Null {
		return j.Value{}, fmt.Errorf("nudge action requires non-null idle state and config")
	}
	if count.Kind == j.Undefined {
		count = j.Num(0)
	}
	if !idle.Get("isIdle").Truthy() {
		return fields(j.Field("action", j.Str("none")), j.Field("reason", j.Str("agent is active")), j.Field("nudgeCount", count)), nil
	}
	max := j.First(config.Get("maxNudgeCount"), j.Num(3))
	for _, value := range []j.Value{max, count, idle.Get("idleSeconds"), idle.Get("thresholdSeconds")} {
		if err := value.CheckCoercion(); err != nil {
			return j.Value{}, err
		}
	}
	seconds := j.NumberString(math.Floor(idle.Get("idleSeconds").JSNumber() + 0.5))
	if count.JSNumber() >= max.JSNumber() {
		return fields(j.Field("action", j.Str("blocked")), j.Field("reason", j.Str(fmt.Sprintf("agent idle after %s nudges (max=%s), escalating to blocked", count.JSString(), max.JSString()))), j.Field("nudgeCount", count), j.Field("message", j.Str(fmt.Sprintf("Agent has been idle for %ss after %s nudges. Operator intervention required.", seconds, count.JSString())))), nil
	}
	next := plusOne(count)
	message := j.First(config.Get("nudgeMessage"), j.Str(defaultNudge))
	return fields(j.Field("action", j.Str("nudge")), j.Field("reason", j.Str(fmt.Sprintf("agent idle for %ss (threshold=%ss), sending nudge %s/%s", seconds, idle.Get("thresholdSeconds").JSString(), next.JSString(), max.JSString()))), j.Field("nudgeCount", next), j.Field("message", message)), nil
}

type EnforcerEffects interface {
	Signals(context.Context, j.Value) (j.Value, error)
	Log(context.Context, string) error
	Telemetry(context.Context, j.Value) error
	Wait(context.Context, time.Duration) error
}
type EnforcerInput struct {
	Root    string
	Options j.Value
	Now     func() time.Time
}

// RunEnforcer owns only the source idle/nudge loop. Signal collection and
// telemetry keep their canonical owners; telemetry rejection is best effort.
func RunEnforcer(ctx context.Context, in EnforcerInput, effects EnforcerEffects) (j.Value, error) {
	if effects == nil {
		return j.Value{}, fmt.Errorf("canonical enforcer signal/log/wait bindings unavailable")
	}
	config, err := IdleConfig(in.Options)
	if err != nil {
		return j.Value{}, err
	}
	limit := integer(in.Options.Get("maxIterations"), 100)
	count := j.Num(integer(in.Options.Get("initialNudgeCount"), 0))
	session := text(in.Options.Get("sessionId"))
	now := in.Now
	if now == nil {
		now = time.Now
	}
	for iteration := float64(0); iteration < limit; iteration++ {
		if err := ctx.Err(); err != nil {
			return j.Value{}, err
		}
		signals, err := effects.Signals(ctx, fields(j.Field("rootDir", j.Str(in.Root)), j.Field("sessionId", j.Str(session)), j.Field("workspaceRoot", j.First(in.Options.Get("workspaceRoot"), j.Str(in.Root)))))
		if err != nil {
			return j.Value{}, err
		}
		idle, err := IdleState(signals, config)
		if err != nil {
			return j.Value{}, err
		}
		action, err := NudgeAction(idle, count, config)
		if err != nil {
			return j.Value{}, err
		}
		switch action.Get("action").Text {
		case "none":
			count = j.Num(0)
		case "nudge":
			count = action.Get("nudgeCount")
			for _, line := range []string{"[todo-enforcer] " + action.Get("reason").Text, "[todo-enforcer] nudge: " + action.Get("message").JSString()} {
				if err = effects.Log(ctx, line); err != nil {
					return j.Value{}, err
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
			event := fields(j.Field("rootDir", j.Str(root)), j.Field("sessionId", j.Str(sid)), j.Field("role", j.Str("system")), j.Field("kind", j.Str("enforcer.nudge")), j.Field("turnId", j.Str("enforcer-"+strconv.FormatInt(now().UnixMilli(), 36))), j.Field("text", fields(j.Field("message", action.Get("message")), j.Field("nudgeCount", count), j.Field("idleSeconds", idle.Get("idleSeconds")))))
			_ = effects.Telemetry(ctx, event)
		case "blocked":
			for _, line := range []string{"[todo-enforcer] " + action.Get("reason").Text, "[todo-enforcer] BLOCKED: " + action.Get("message").Text} {
				if err = effects.Log(ctx, line); err != nil {
					return j.Value{}, err
				}
			}
			return fields(j.Field("exitCode", j.Num(2)), j.Field("action", j.Str("blocked")), j.Field("nudgeCount", count), j.Field("idleState", idle)), nil
		}
		// Source waits after every nonblocked iteration, including the final one.
		seconds := j.First(config.Get("checkIntervalSeconds"), j.Num(30)).JSNumber()
		if err = effects.Wait(ctx, time.Duration(seconds*float64(time.Second))); err != nil {
			return j.Value{}, err
		}
	}
	return fields(j.Field("exitCode", j.Num(0)), j.Field("action", j.Str("completed")), j.Field("nudgeCount", count)), nil
}
