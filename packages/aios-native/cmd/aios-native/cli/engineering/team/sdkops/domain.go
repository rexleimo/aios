package sdkops

import (
	"context"
	"encoding/json"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	phaseapp "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state/dispatch"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Domain exposes actual domain operations. Test scenarios and observed verdicts
// remain outside this ABI; inputs never select fabricated authority or cleanup.
func Domain(ctx context.Context, op string, raw json.RawMessage, journalHandler func(json.RawMessage) (any, bool, error)) (any, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, true, err
	}
	if out, handled, err := operationalSDK(ctx, op, raw); handled {
		return out, true, err
	}
	switch op {
	case "enforcer-config", "enforcer-idle", "enforcer-action":
		v, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		if op == "enforcer-config" {
			out, err := operations.IdleConfig(v)
			return out, true, err
		}
		if op == "enforcer-idle" {
			out, err := operations.IdleState(v.Get("signals"), v.Get("config"))
			return out, true, err
		}
		out, err := operations.NudgeAction(v.Get("idleState"), v.Get("nudgeCount"), v.Get("config"))
		return out, true, err
	case "persist-dispatch-evidence":
		var in struct {
			Root      string         `json:"rootDir"`
			Session   string         `json:"sessionId"`
			Report    map[string]any `json:"report"`
			ElapsedMS float64        `json:"elapsedMs"`
			Now       *int64         `json:"nowMs"`
		}
		if err := text16.Unmarshal(raw, &in); err != nil {
			return nil, true, err
		}
		now := time.Now()
		if in.Now != nil {
			now = time.UnixMilli(*in.Now)
		}
		owner := &executioncontext.Context{Workspace: in.Root}
		if err := owner.Open(); err != nil {
			return nil, true, err
		}
		defer owner.Close()
		if in.Report == nil {
			in.Report = map[string]any{}
		}
		adapter := bindings.DispatchEvidence{Data: owner.Data, Now: func() time.Time { return now }, Started: now.Add(-time.Duration(in.ElapsedMS * float64(time.Millisecond)))}
		if err := adapter.Persist(ctx, application.Options{Session: in.Session}, in.Report); err != nil {
			return nil, true, err
		}
		return in.Report["dispatchEvidence"], true, nil
	case "dispatch-evidence-project":
		v, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		now := time.Now()
		if n := v.Get("nowMs"); n.Kind == j.Number {
			now = time.UnixMilli(int64(n.Num))
		}
		in, err := dispatch.Build(dispatch.Input{Session: v.Get("sessionId").Text, Artifact: v.Get("artifactPath").Text, Report: v.Get("report"), Now: now, ElapsedMS: v.Get("elapsedMs").Num})
		if err != nil {
			return nil, true, err
		}
		checkpoint := in.Checkpoint
		if in.EventAfterWrite != nil {
			in.Event, err = in.EventAfterWrite()
			if err != nil {
				return nil, true, err
			}
		}
		if in.CheckpointForEvent != nil {
			checkpoint = in.CheckpointForEvent(int(v.Get("eventSequence").Num))
		}
		return map[string]any{"payload": in.Payload, "event": in.Event, "checkpoint": checkpoint, "mode": in.Mode, "jobCount": in.JobCount}, true, nil
	case "finalize-phase":
		var in phaseapp.Input
		if err := text16.Unmarshal(raw, &in); err != nil {
			return nil, true, err
		}
		return phaseapp.Finalize(in), true, nil
	case "watchdog-decision", "watchdog-readiness", "status-skill-options":
		v, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		if op == "watchdog-decision" {
			return operations.WatchdogDecision(v), true, nil
		}
		if op == "watchdog-readiness" {
			return operations.WatchdogReadiness(v), true, nil
		}
		return operations.StatusSkillOptions(v), true, nil
	case "normalize-handoff":
		v, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		return dag.NormalizeHandoff(v), true, nil
	case "extract-handoff":
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return nil, true, err
		}
		return groupchat.ExtractHandoff(text), true, nil
	case "normalize-groupchat-config":
		value, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		return groupchat.NormalizeConfigValue(value), true, nil
	case "groupchat-rounds":
		var p dag.Plan
		err := json.Unmarshal(raw, &p)
		return groupchat.Rounds(p), true, err
	case "parse-harness-output":
		var text string
		err := json.Unmarshal(raw, &text)
		return lifecycle.ParseIteration(text), true, err
	case "normalize-outcome", "cadence-backoff":
		var in struct {
			Iteration map[string]any            `json:"record"`
			Previous  scheduling.Backoff        `json:"previousBackoff"`
			Cadence   *scheduling.CadenceState  `json:"previousCadence"`
			Config    *scheduling.CadenceConfig `json:"config"`
			Now       *int64                    `json:"nowMs"`
		}
		if err := text16.Unmarshal(raw, &in); err != nil {
			return nil, true, err
		}
		if in.Iteration == nil {
			if err := text16.Unmarshal(raw, &in.Iteration); err != nil {
				return nil, true, err
			}
		}
		now := time.Now()
		if in.Now != nil {
			now = time.UnixMilli(*in.Now)
		}
		i, err := scheduling.Normalize(in.Iteration, now)
		if err != nil {
			return nil, true, err
		}
		if op == "normalize-outcome" {
			return scheduling.Object(i), true, nil
		}
		config := scheduling.DefaultCadence()
		if in.Config != nil {
			config = *in.Config
		}
		if err = config.Validate(); err != nil {
			return nil, true, err
		}
		return map[string]any{"cadence": scheduling.Cadence(in.Cadence, i, float64(now.UnixMilli()), config), "backoff": scheduling.NextBackoff(in.Previous, i, now)}, true, nil
	case "quota":
		var in struct {
			Spend    []scheduling.Spend      `json:"spend"`
			Config   *scheduling.QuotaConfig `json:"config"`
			Now      float64                 `json:"nowMs"`
			Material bool                    `json:"material"`
			Charge   bool                    `json:"charge"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, err
		}
		config := scheduling.DefaultQuota()
		if in.Config != nil {
			config = *in.Config
		}
		if err := config.Validate(); err != nil {
			return nil, true, err
		}
		if in.Charge {
			in.Spend = scheduling.Charge(in.Spend, in.Material, in.Now, config)
		}
		return scheduling.Quota(in.Spend, in.Now, config), true, nil
	case "should-run":
		var in scheduling.GateInput
		err := json.Unmarshal(raw, &in)
		return scheduling.ShouldRun(in), true, err
	case "legacy-lease":
		var in struct {
			Owner    journal.Owner    `json:"owner"`
			Self     int              `json:"self"`
			Identity journal.Identity `json:"identity"`
		}
		err := json.Unmarshal(raw, &in)
		return journal.LegacyLease(in.Owner, in.Self, in.Identity), true, err
	case "build-replay":
		in, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		out, err := state.ApplyReplayDocument(in.Get("dispatchPlan"), in.Get("replay"))
		return out, true, err
	case "build-work-queue":
		var in struct {
			Phase    dag.Phase      `json:"phase"`
			PhaseID  string         `json:"phaseId"`
			Items    []dag.WorkItem `json:"items"`
			Upstream []string       `json:"upstream"`
			Parallel int            `json:"maxParallel"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, err
		}
		if in.Phase.ID == "" {
			in.Phase.ID = in.PhaseID
		}
		if in.Parallel < 1 {
			in.Parallel = 2
		}
		entries := dag.BoundedQueue(in.Phase, in.Items, in.Upstream, in.Parallel)
		return dag.Queue{Enabled: len(entries) > 0, Max: in.Parallel, Entries: entries}, true, nil
	case "load-replay":
		var in struct {
			Directory string `json:"artifactDir"`
			Relative  string `json:"relativeDir"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, err
		}
		out, err := state.LoadReplayDocument(in.Directory, in.Relative)
		return out, true, err
	case "guard-replay":
		var in struct {
			Artifact string `json:"artifactPath"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, err
		}
		return nil, true, state.GuardReplay(ctx, nil, in.Artifact)
	case "create-snapshot", "create-pre-mutation-snapshot", "snapshot-rollback":
		var in struct {
			Root     string    `json:"rootDir"`
			Session  string    `json:"sessionId"`
			Job      dag.Job   `json:"job"`
			Phase    dag.Phase `json:"phase"`
			Manifest string    `json:"manifestPath"`
			DryRun   bool      `json:"dryRun"`
			Now      *int64    `json:"nowMs"`
		}
		if err := text16.Unmarshal(raw, &in); err != nil {
			return nil, true, err
		}
		now := time.Now()
		if in.Now != nil {
			now = time.UnixMilli(*in.Now)
		}
		if op == "snapshot-rollback" {
			out, err := state.Restore(in.Root, in.Manifest, in.DryRun, now)
			return out, true, err
		}
		manifest, snapshot, err := state.CreateSnapshot(in.Root, in.Session, in.Job, in.Phase, now)
		if op == "create-pre-mutation-snapshot" {
			if err != nil || snapshot == nil {
				return nil, true, err
			}
			return map[string]any{"enabled": true, "createdAt": snapshot.Created, "targetCount": len(snapshot.Targets), "manifestPath": manifest, "backupPath": snapshot.Backup, "restoreHint": snapshot.Hint}, true, nil
		}
		return map[string]any{"manifestPath": manifest, "snapshot": snapshot}, true, err
	case "merge-gate":
		var in struct {
			Plan         dag.Plan  `json:"plan"`
			Job          dag.Job   `json:"job"`
			Dependencies []dag.Run `json:"dependencies"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, true, err
		}
		return dag.Merge(in.Plan, in.Job, in.Dependencies), true, nil
	case "journal":
		return journalHandler(raw)
	case "journal-transform":
		v, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		out, err := journal.Transform(v.Get("method").Text, v.Get("args").Items, time.Now())
		return out, true, err
	case "journal-read-json":
		var file string
		if err := json.Unmarshal(raw, &file); err != nil {
			return nil, true, err
		}
		return journal.ReadJSON(file), true, nil
	case "normalize-journal-summary", "normalize-journal-iteration", "normalize-journal-pacing":
		v, err := j.Parse(raw)
		if err != nil {
			return nil, true, err
		}
		now := time.Now()
		if n := v.Get("nowMs"); n.Kind == j.Number {
			now = time.UnixMilli(int64(n.Num))
		}
		if op == "normalize-journal-pacing" {
			return journal.SourcePacing(v), true, nil
		}
		if op == "normalize-journal-summary" {
			out, err := journal.SourceSummary(v, now)
			return out, true, err
		}
		out, err := journal.SourceIteration(v, now)
		return out, true, err
	default:
		return nil, false, nil
	}
}
