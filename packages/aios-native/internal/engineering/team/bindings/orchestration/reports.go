package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	entropybinding "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/adapters/entropy"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/clarity"
	pg "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/planning"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type EntropyRequest = entropybinding.Request
type EntropyPort interface {
	Execute(context.Context, EntropyRequest) (json.RawMessage, error)
}

func truthyEnv(value string) bool {
	switch text16.RootLower(text16.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
func entropyEnabled(env map[string]string) bool {
	switch text16.RootLower(text16.TrimSpace(env["AIOS_ENTROPY_AUTO"])) {
	case "0", "false", "no", "off":
		return false
	}
	return true
}

func (h *Host) ProjectReport(ctx context.Context, prepared application.Preparation, report map[string]any) error {
	raw, err := text16.Marshal(report)
	if err != nil {
		return err
	}
	document, err := j.Parse(raw)
	if err != nil {
		return err
	}
	dispatch, run := document.Get("dispatchPlan"), document.Get("dispatchRun")
	now := time.Now()
	manifest := p.Capabilities(dispatch, prepared.Options.Mode, text(run.Get("runtime").Get("id")), now)
	learn := j.Value{Kind: j.Null}
	var policy *Policy
	_, defaultPreparation := prepared.Details.(*preparationState)
	if details, ok := prepared.Details.(*preparationState); ok {
		learn = details.learn
		runs := []dag.Run{}
		if run.Get("jobRuns").Kind == j.Array {
			encoded, err := j.Stringify(run.Get("jobRuns"), 0)
			if err != nil {
				return err
			}
			if err = text16.Unmarshal(encoded, &runs); err != nil {
				return err
			}
		}
		policy = pg.BuildPolicy(details.learn, details.overlay, prepared.Dispatch, runs, run.Truthy(), text(run.Get("error")), run.Get("ok").Kind == j.Boolean && run.Get("ok").Bool)
		policy = pg.ReleaseGuard(pg.EffectivePolicy(policy, details.preflight, details.learn), details.preflight)
	} else if existing, ok := report["effectiveDispatchPolicy"].(*Policy); ok {
		policy = existing
	}
	gate := j.Value{Kind: j.Null}
	if defaultPreparation && prepared.Options.Mode == "live" && run.Truthy() {
		gate = clarity.Evaluate(prepared.Options.Session, learn, run, h.config.Context.Env)
		if gate.Get("needsHuman").Bool {
			gate.Set("evidence", h.clarityEvidence(ctx, prepared.Options.Session, gate, now))
			if policy == nil {
				policy = &Policy{Blockers: []string{}, Advisories: []string{}, Actions: []Action{}, Preferences: []pg.Preference{}, Notes: []string{}}
			}
			policy.Status, policy.Parallelism = "blocked", "serial-only"
			policy.Blockers = addString(policy.Blockers, "gate.clarity-human")
			policy.Actions = append(policy.Actions, sourceAction("command", "aios entropy-gc dry-run --session "+prepared.Options.Session+" --format json", "gate.clarity-human"), sourceAction("command", "aios orchestrate --session "+prepared.Options.Session+" --dispatch local --execute live --format json", "gate.clarity-human"))
			policy.Notes = append(policy.Notes, "Clarity gate required human input before continuing automation.")
		}
		report["clarityGate"] = gate
	}
	if defaultPreparation && prepared.Options.Mode == "live" && run.Truthy() && run.Get("ok").Kind == j.Boolean && run.Get("ok").Bool && prepared.Options.Session != "" && entropyEnabled(h.config.Context.Env) {
		if h.config.Entropy == nil {
			return fmt.Errorf("canonical entropy-gc observation/effect binding unavailable")
		}
		mode := "auto"
		if gate.Get("needsHuman").Bool {
			mode = "off"
		}
		raw, err := h.config.Entropy.Execute(ctx, EntropyRequest{Root: h.config.Context.Workspace, Session: prepared.Options.Session, Mode: mode, Retain: clarity.Positive(h.config.Context.Env["AIOS_ENTROPY_RETAIN"], 5), MinAgeHours: clarity.Positive(h.config.Context.Env["AIOS_ENTROPY_MIN_AGE_HOURS"], 24), PersistEvidence: true})
		if err != nil {
			return err
		}
		value, err := j.Parse(raw)
		if err != nil {
			return err
		}
		if value.Truthy() {
			report["entropyGc"] = value
		}
	}
	if policy != nil {
		report["effectiveDispatchPolicy"] = policy
	}
	telemetry := p.Telemetry(dispatch, run, now)
	report["executorCapabilityManifest"], report["workItemTelemetry"], report["dispatchInsights"] = manifest, telemetry, p.Insights(dispatch, run, telemetry, manifest, gate, now)
	return nil
}

func (h *Host) clarityEvidence(ctx context.Context, session string, gate j.Value, now time.Time) j.Value {
	result := func(value map[string]any) j.Value {
		raw, _ := text16.Marshal(value)
		out, _ := j.Parse(raw)
		return out
	}
	if session == "" {
		return result(map[string]any{"persisted": false, "reason": "session-required"})
	}
	fail := func(err error) j.Value {
		return result(map[string]any{"persisted": false, "mode": "contextdb", "eventKind": "orchestration.human-gate", "error": err.Error()})
	}
	if err := h.config.Context.Open(); err != nil {
		return fail(err)
	}
	metrics := gate.Get("metrics")
	values := func(value j.Value) []string {
		out := []string{}
		for _, raw := range value.Items {
			if value := text(raw); value != "" {
				out = append(out, value)
			}
		}
		return out
	}
	summary := "Clarity gate requires human input for session " + session + ": " + strings.Join(values(gate.Get("reasons")), "; ")
	turn := contextdb.Record{"turnId": "clarity:" + now.UTC().Format("20060102T150405") + fmt.Sprintf("%03dZ", now.Nanosecond()/1e6) + ":summary", "turnType": "verification", "environment": "orchestrate", "hindsightStatus": "evaluated", "outcome": "ambiguous"}
	eventInput := contextdb.Record{"sessionId": session, "role": "assistant", "kind": "orchestration.human-gate", "text": summary, "turn": turn, "refs": []string{}}
	if ids := values(metrics.Get("dispatchTurnIds")); len(ids) > 0 {
		turn["parentTurnId"] = ids[0]
	}
	if refs := values(metrics.Get("dispatchWorkItemRefs")); len(refs) > 0 {
		turn["workItemRefs"] = refs
	}
	event, err := h.config.Context.Data.AppendEvent(ctx, eventInput)
	if err != nil {
		return fail(err)
	}
	eventID := fmt.Sprintf("%s#%v", session, event["seq"])
	evidence := []string{"event=" + eventID, "needsHuman=true"}
	for _, key := range []string{"blockedCheckpoints", "blockedCheckpointsTotal", "blockedCheckpointsExcluded", "conflictingRecommendations", "filesTouched"} {
		evidence = append(evidence, key+"="+metrics.Get(key).JSString())
	}
	evidence = append(evidence, "riskSignals="+metrics.Get("riskSignalCount").JSString(), "sensitiveCommands="+fmt.Sprint(len(metrics.Get("sensitiveCommandSignals").Items)), "externalWrites="+fmt.Sprint(len(metrics.Get("externalWriteSignals").Items)), "boundaries="+fmt.Sprint(len(metrics.Get("boundaryCrossingSignals").Items)))
	checkpoint, err := h.config.Context.Data.WriteCheckpoint(ctx, contextdb.Record{"sessionId": session, "summary": summary, "status": "blocked", "nextActions": values(gate.Get("nextActions")), "artifacts": []string{}, "telemetry": contextdb.Record{"verification": contextdb.Record{"result": "partial", "evidence": strings.Join(evidence, "; ")}, "retryCount": 0, "elapsedMs": 0, "failureCategory": "clarity-needs-input", "cost": contextdb.Record{}}})
	if err != nil {
		return fail(err)
	}
	return result(map[string]any{"persisted": true, "mode": "contextdb", "eventKind": "orchestration.human-gate", "eventId": eventID, "checkpointId": fmt.Sprintf("%s#C%v", session, checkpoint["seq"]), "checkpointStatus": "blocked"})
}
