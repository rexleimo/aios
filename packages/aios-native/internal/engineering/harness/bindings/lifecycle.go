package bindings

import (
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"strings"
	"time"
)

// IterationContext is the canonical ContextDB adapter shared by Harness and SDK.
type IterationContext struct{ Data *store.Store }

func (c IterationContext) Checkpoint(ctx context.Context, summary map[string]any, i scheduling.Iteration) (any, error) {
	if i.SessionID == "" {
		return map[string]any{"persisted": false, "reason": "missing-session-id"}, nil
	}
	meta, err := c.Data.GetSessionMeta(ctx, i.SessionID)
	if err != nil || meta == nil {
		return map[string]any{"persisted": false, "reason": "missing-session-meta"}, nil
	}
	row := scheduling.Consequences[i.Outcome]
	verification := row.Verification
	if verification == "" {
		verification = "unknown"
	}
	evidence := "stage=" + i.Stage + " outcome=" + i.Outcome
	if len(i.Evidence) > 0 {
		evidence += " evidence=" + strings.Join(i.Evidence, "; ")
	}
	telemetry := contextdb.Record{"verification": contextdb.Record{"result": verification, "evidence": evidence}}
	if i.FailureClass != "none" {
		telemetry["failureCategory"] = i.FailureClass
	}
	checkpoint, err := c.Data.WriteCheckpoint(ctx, contextdb.Record{"sessionId": i.SessionID, "summary": "[" + i.Stage + "] " + i.Summary, "status": i.CheckpointStatus, "nextActions": scheduling.Strings(strings.Split(i.NextAction, "|")), "artifacts": scheduling.Strings(append(append([]string{}, i.Evidence...), i.KeyChanges...)), "telemetry": telemetry})
	if err != nil {
		return map[string]any{"persisted": false, "reason": "checkpoint-write-failed", "error": err.Error()}, nil
	}
	return map[string]any{"persisted": true, "checkpointId": fmt.Sprintf("%s#C%v", i.SessionID, checkpoint["seq"]), "checkpoint": checkpoint}, nil
}
func (c IterationContext) Continuity(ctx context.Context, objective string, i scheduling.Iteration) error {
	return c.Data.WriteContinuity(ctx, i.SessionID, contextdb.Record{"intent": objective, "summary": i.Summary, "touchedFiles": i.KeyChanges, "nextActions": scheduling.Strings([]string{i.NextAction})})
}

type loopHost struct{ host *Host }

func (l loopHost) Claim(ctx context.Context, session string) (func() error, error) {
	owner, err := journal.ClaimSessionOwner(l.host.Store(session), 0)
	if err != nil {
		return nil, err
	}
	return owner.Stop, nil
}
func (l loopHost) Readiness(ctx context.Context, in lifecycle.TurnInput) ([]string, error) {
	if err := l.host.requireChecks(); err != nil {
		return nil, err
	}
	return l.host.config.Checks.Loop(ctx, in)
}
func (l loopHost) Prepare(ctx context.Context, in lifecycle.TurnInput) error {
	if l.host.config.PlanRuntime != nil {
		return l.host.config.PlanRuntime.Prepare(ctx, in)
	}
	inspection, err := l.host.Workflow.Host.Inspect(ctx)
	if err != nil {
		return err
	}
	if !inspection.LegacyView.Present || inspection.LegacyView.Null {
		return nil
	}
	return errors.New("canonical Workflow runtime task bookkeeping adapter unavailable")
}
func (l loopHost) Complete(ctx context.Context, in lifecycle.TurnInput, i scheduling.Iteration) error {
	if l.host.config.PlanRuntime != nil {
		return l.host.config.PlanRuntime.Complete(ctx, in, i)
	}
	inspection, err := l.host.Workflow.Host.Inspect(ctx)
	if err != nil {
		return err
	}
	if !inspection.LegacyView.Present || inspection.LegacyView.Null {
		return nil
	}
	return errors.New("canonical Workflow runtime task bookkeeping adapter unavailable")
}
func (l loopHost) Offload(ctx context.Context, in lifecycle.TurnInput, t lifecycle.Turn, i scheduling.Iteration) error {
	if l.host.config.Offload != nil {
		return l.host.config.Offload.Capture(ctx, in, t, i)
	}
	return errors.New("canonical Harness turn offload capture binding unavailable")
}

// lifecycleHooks supplies the source's local text callbacks and audit trail.
// Session close remains visibly failed until its canonical owner is supplied
// through Config.Hooks; a missing owner cannot become a successful candidate.
type lifecycleHooks struct{ host *Host }

func (h lifecycleHooks) Hook(ctx context.Context, name string, in lifecycle.TurnInput, outcome *scheduling.Iteration) (string, error) {
	phase := map[string]string{"onTurnStart": "turn-start", "onTurnComplete": "turn-complete", "onBeforeContinuityCommit": "pre-continuity-commit", "onSessionEnd": "session-end"}[name]
	store := h.host.Store(in.Session)
	event := func(status, verdict, detail string) {
		entry := map[string]any{"kind": "lifecycle-hook", "component": "solo-runtime", "hook": name, "phase": phase, "iteration": in.Iteration, "status": status, "ts": h.host.config.Clock.Now().UTC().Format(time.RFC3339Nano)}
		if verdict != "" {
			entry["verdict"], entry["detail"] = verdict, detail
		}
		// Source hook audit is best effort; it never grants execution authority.
		_ = store.Event(entry)
	}
	event("start", "", "")
	if err := ctx.Err(); err != nil {
		event("cancelled", "cancelled", err.Error())
		return "cancelled", nil
	}
	detail := ""
	switch name {
	case "onTurnStart":
		detail = fmt.Sprintf("iteration %d started", in.Iteration)
	case "onTurnComplete":
		fields := map[string]any{"sessionId": "hook-session", "iteration": 1}
		if outcome != nil {
			fields = scheduling.Object(*outcome)
		}
		normalized, err := scheduling.Normalize(fields, h.host.config.Clock.Now())
		if err != nil {
			event("error", "failed", err.Error())
			return "failed", nil
		}
		detail = "outcome=" + normalized.Outcome + " failureClass=" + normalized.FailureClass
	case "onBeforeContinuityCommit":
		status := "running"
		if outcome != nil && strings.TrimSpace(outcome.CheckpointStatus) != "" {
			status = strings.TrimSpace(outcome.CheckpointStatus)
		}
		detail = "checkpointStatus=" + status
	case "onSessionEnd":
		event("error", "failed", "canonical session finalizer binding unavailable; candidate completion unproved")
		return "failed", nil
	default:
		event("error", "failed", "unsupported Harness lifecycle hook: "+name)
		return "failed", nil
	}
	event("ok", "ok", detail)
	return "ok", nil
}
