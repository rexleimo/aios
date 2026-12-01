package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"strings"
	"time"
)

func Run(ctx context.Context, o Options, d Dependencies) (result Result, err error) {
	if d.Turns == nil {
		return result, errors.New("runSoloHarnessLoop requires executeTurn")
	}
	if d.Context == nil || d.Host == nil {
		return result, errors.New("harness context and workflow host ports are required")
	}
	if d.Clock == nil {
		d.Clock = RealClock{}
	}
	if d.Store.Now == nil {
		d.Store.Now = d.Clock.Now
	}
	// Close the active transport on every path, including callback panic, hook or
	// storage failure. Completion never gets ahead of reader/waiter cleanup.
	var release func() error
	closeAttempted := false
	var transportErr error
	settle := func() error {
		if !closeAttempted {
			closeAttempted = true
			transportErr = closeTurns(d.Turns)
		}
		return transportErr
	}
	defer func() {
		closeErr := settle()
		if v := recover(); v != nil {
			err = fmt.Errorf("harness callback panic: %v", v)
		}
		if closeErr != nil {
			err = errors.Join(err, closeErr)
			result = Result{}
		} else if release != nil {
			err = errors.Join(err, release())
		}
	}()
	if o.Pacing != nil {
		if err = o.Pacing.Quota.Validate(); err != nil {
			return result, err
		}
		if err = o.Pacing.Cadence.Validate(); err != nil {
			return result, err
		}
	}
	summary, err := d.Store.Summary()
	if err != nil {
		return result, err
	}
	if summary == nil {
		summary, err = d.Store.WriteSummary(map[string]any{"sessionId": o.Session, "objective": o.Objective, "provider": o.Provider, "clientId": o.Client, "profile": o.Profile})
		if err != nil {
			return result, err
		}
	}
	release, err = d.Host.Claim(ctx, o.Session)
	if err != nil {
		return result, err
	}
	input := func(n int, bypass bool) TurnInput {
		return TurnInput{o.Session, scheduling.Text(summary["objective"]), scheduling.Text(summary["provider"]), scheduling.Text(summary["clientId"]), scheduling.Text(summary["profile"]), n, summary, bypass, o.Resume}
	}
	event := func(n int, status string) {
		_ = d.Store.Event(map[string]any{"kind": "iteration-lifecycle", "iteration": n, "status": status, "ts": d.Clock.Now().UTC().Format(time.RFC3339Nano)})
	}
	stalls, lastStalledHook := 0, ""
	hook := func(name string, in TurnInput, i *scheduling.Iteration) error {
		if d.Hooks == nil {
			return nil
		}
		verdict, e := d.Hooks.Hook(ctx, name, in, i)
		if verdict == "ok" {
			stalls = 0
			lastStalledHook = ""
		} else if verdict == "timed-out" {
			stalls++
			lastStalledHook = name
		}
		return e
	}
	normalize := func(fields map[string]any, n int) (scheduling.Iteration, error) {
		copy := map[string]any{"sessionId": o.Session, "iteration": n}
		for k, v := range fields {
			copy[k] = v
		}
		return scheduling.Normalize(copy, d.Clock.Now())
	}
	finish := func(stopped bool, reason string, n int, decision *scheduling.Decision) (Result, error) {
		if e := hook("onSessionEnd", input(n, false), nil); e != nil {
			return Result{}, e
		}
		return Result{summary, stopped, decision}, nil
	}
	persist := func(i scheduling.Iteration, t Turn, terminal bool) error {
		if terminal {
			if e := settle(); e != nil {
				return e
			}
		}
		var e error
		summary, e = d.persist(ctx, summary, i, t)
		return e
	}
	reasons, err := d.Host.Readiness(ctx, input(0, false))
	if err != nil {
		return result, err
	}
	if len(reasons) > 0 {
		i, e := normalize(map[string]any{"outcome": "failed", "stage": "handoff", "summary": "Harness blocked by dry-run readiness check: " + strings.Join(reasons, "; "), "shouldStop": true, "failureClass": "safety-gate"}, 0)
		if e != nil {
			return result, e
		}
		if e = persist(i, Turn{}, true); e != nil {
			return result, e
		}
		return Result{Summary: summary}, nil
	}
	maxIterations := o.MaxIterations
	if maxIterations < 1 {
		maxIterations = 20
	}
	iteration := number(summary["lastIteration"]) + 1
	acknowledged, bypassUsed, bypassActive := true, false, false
	for iteration <= maxIterations {
		if err = ctx.Err(); err != nil {
			return result, err
		}
		control, e := d.Store.Read("control.json")
		if e != nil {
			return result, e
		}
		if control["stopRequested"] == true {
			i, e := normalize(map[string]any{"outcome": "stopped", "summary": "Stop requested by operator.", "stage": "handoff", "evidence": []string{"operator stop requested"}, "nextAction": "Inspect harness status and resume when ready.", "shouldStop": true, "failureClass": "stop-requested"}, iteration)
			if e != nil {
				return result, e
			}
			if e = persist(i, Turn{}, true); e != nil {
				return result, e
			}
			return finish(true, "control-stop-request", iteration, nil)
		}
		backoff := decode[scheduling.Backoff](summary["backoff"])
		if backoff.Until != nil {
			until, e := time.Parse(time.RFC3339Nano, *backoff.Until)
			if e == nil && until.After(d.Clock.Now()) {
				if e = d.Clock.Sleep(ctx, until.Sub(d.Clock.Now())); e != nil {
					return result, e
				}
			}
		}
		pacing := decode[struct {
			Quota struct {
				Spend []scheduling.Spend `json:"spend"`
			} `json:"quota"`
			Cadence *scheduling.CadenceState `json:"cadence"`
			Noops   int                      `json:"consecutiveNoop"`
		}](summary["pacing"])
		if o.Pacing != nil && !bypassActive {
			var quota *scheduling.QuotaState
			if o.Pacing.Quota.Enabled {
				q := scheduling.Quota(pacing.Quota.Spend, float64(d.Clock.Now().UnixMilli()), o.Pacing.Quota)
				quota = &q
			}
			cadence, quiet := pacing.Cadence, o.Pacing.Quiet
			if acknowledged {
				cadence = nil
				quiet = nil
			}
			decision := scheduling.ShouldRun(scheduling.GateInput{LastOutcome: scheduling.Text(summary["lastOutcome"]), LastStatus: scheduling.Text(summary["status"]), LastFailure: scheduling.Text(summary["lastFailureClass"]), Quota: quota, Cadence: cadence, Noops: pacing.Noops, QuietThreshold: quiet, Acknowledged: acknowledged, Now: float64(d.Clock.Now().UnixMilli())})
			state := object(summary["pacing"])
			state["lastDecision"] = object(decision)
			summary["pacing"] = state
			if decision.Action == "wait" {
				if e = d.Clock.Sleep(ctx, time.Duration(decision.Wake)*time.Millisecond); e != nil {
					return result, e
				}
				event(iteration, "pacing-wait")
				continue
			}
			if decision.Action == "ask" || decision.Action == "quiet" {
				outcome, failure := "human-gate", "safety-gate"
				message, next := "Pacing gate requests operator decision: "+decision.Reason+".", "Review the request and resume explicitly when ready."
				if decision.Action == "quiet" {
					outcome = "stopped"
					failure = "stop-requested"
					message = "Pacing gate shut down after unchanged polls: " + decision.Reason + "."
					next = "Objective made no progress across consecutive polls; resume explicitly with a refined objective."
				}
				i, e := normalize(map[string]any{"outcome": outcome, "stage": "handoff", "summary": message, "evidence": []string{"shouldRun=" + decision.Action, "reason=" + decision.Reason}, "nextAction": next, "shouldStop": true, "failureClass": failure}, iteration)
				if e != nil {
					return result, e
				}
				if e = persist(i, Turn{}, true); e != nil {
					return result, e
				}
				return finish(false, "pacing-"+decision.Action, iteration, &decision)
			}
		}
		in := input(iteration, bypassActive)
		if e = hook("onTurnStart", in, nil); e != nil {
			return result, e
		}
		_ = d.Host.Prepare(ctx, in)
		event(iteration, "started")
		turn, e := d.Turns.Execute(ctx, in)
		if e != nil {
			return result, e
		}
		i, e := normalize(turn.Fields, iteration)
		if e != nil {
			return result, e
		}
		if bypassActive {
			fields := scheduling.Object(i)
			fields["outcome"] = "human-gate"
			fields["shouldStop"] = true
			if i.FailureClass == "none" {
				fields["failureClass"] = "safety-gate"
			}
			fields["summary"] = "[safe-bypass] " + i.Summary
			fields["evidence"] = append(i.Evidence, "safe-bypass: material claims rejected by harness (code-level seal)")
			i, e = scheduling.Normalize(fields, d.Clock.Now())
			if e != nil {
				return result, e
			}
		}
		bypassActive = false
		canBypass := i.ShouldStop && scheduling.Consequences[i.Outcome].Operator && o.Pacing != nil && o.Pacing.SafeBypass && !bypassUsed
		if i.ShouldStop && !canBypass {
			if e = settle(); e != nil {
				return result, e
			}
		}
		if o.Pacing != nil {
			acknowledged = false
			spend := scheduling.Charge(pacing.Quota.Spend, i.Material, float64(d.Clock.Now().UnixMilli()), o.Pacing.Quota)
			var cadence *scheduling.CadenceState
			if o.Pacing.Cadence.Enabled {
				v := scheduling.Cadence(pacing.Cadence, i, float64(d.Clock.Now().UnixMilli()), o.Pacing.Cadence)
				cadence = &v
			}
			noops := 0
			if scheduling.Consequences[i.Outcome].Noop {
				noops = pacing.Noops + 1
			}
			state := object(summary["pacing"])
			state["quota"], state["cadence"], state["consecutiveNoop"] = map[string]any{"spend": spend}, cadence, noops
			summary["pacing"] = state
		}
		if e = hook("onTurnComplete", in, &i); e != nil {
			return result, e
		}
		if e = hook("onBeforeContinuityCommit", in, &i); e != nil {
			return result, e
		}
		if e = persist(i, turn, i.ShouldStop && !canBypass); e != nil {
			return result, e
		}
		event(iteration, "completed")
		completedInput := in
		completedInput.Summary = summary
		_ = d.Host.Complete(ctx, completedInput, i)
		_ = d.Host.Offload(ctx, completedInput, turn, i)
		if canBypass {
			bypassUsed = true
			bypassActive = true
			event(iteration, "safe-bypass-granted")
			iteration++
			continue
		}
		if i.ShouldStop {
			return finish(false, "iteration-stop", iteration, nil)
		}
		if stalls >= 3 || decode[scheduling.Backoff](summary["backoff"]).Failures >= 5 {
			fields := map[string]any{"outcome": "failed", "stage": "handoff", "summary": "Aborted after 5 consecutive failures.", "evidence": []string{fmt.Sprintf("consecutiveFailures=%d", decode[scheduling.Backoff](summary["backoff"]).Failures), "lastReportedFailureClass=" + i.FailureClass}, "failureClass": i.FailureClass, "shouldStop": true}
			if stalls >= 3 {
				fields["summary"] = fmt.Sprintf("Aborted after %d consecutive hook stalls (bounded wait expired).", stalls)
				fields["failureClass"] = "runtime-error"
				fields["evidence"] = []string{fmt.Sprintf("consecutiveHookStalls=%d", stalls), fmt.Sprintf("component=solo-runtime hook=%s iteration=%d verdict=timed-out", lastStalledHook, iteration)}
				fields["nextAction"] = "Inspect the hook events for " + lastStalledHook + ", fix or unhook that subscriber, then resume with a fresh objective."
			}
			abort, e := normalize(fields, iteration)
			if e != nil {
				return result, e
			}
			if e = persist(abort, Turn{}, true); e != nil {
				return result, e
			}
			return finish(false, "consecutive-failures-abort", iteration, nil)
		}
		iteration++
	}
	i, e := normalize(map[string]any{"outcome": "human-gate", "stage": "handoff", "summary": fmt.Sprintf("Reached maxIterations (%d).", maxIterations), "evidence": []string{fmt.Sprintf("maxIterations=%d", maxIterations)}, "nextAction": "Review the latest iteration and resume when the objective is ready for another loop.", "shouldStop": true, "failureClass": "safety-gate"}, iteration)
	if e != nil {
		return result, e
	}
	if e = persist(i, Turn{}, true); e != nil {
		return result, e
	}
	return finish(false, "max-iterations", iteration, nil)
}

// 中文注释：终态 checkpoint/journal/continuity 必须在 transport 真实 join
// 成功后写入；失败保留 owner。异常退出复用同一次 Close，不能二次伪造清理。
func closeTurns(turns TurnPort) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("harness transport close panic: %v", v)
		}
	}()
	return turns.Close()
}
