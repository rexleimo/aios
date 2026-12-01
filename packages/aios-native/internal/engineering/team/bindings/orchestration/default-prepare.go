package orchestration

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection"
	pg "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/planning"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/routing"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type preparationState struct {
	learn, overlay j.Value
	preflight      *Preflight
	context        contextPreparation
	replayArtifact string
}

func overlayFor(report j.Value, requested string) (j.Value, error) {
	recs := report.Get("recommendations").Get("all")
	selected := j.Value{Kind: j.Null}
	if requested != "" {
		for _, rec := range recs.Items {
			if rec.Get("targetId").Kind == j.String && rec.Get("targetId").Text == requested {
				selected = rec
				break
			}
		}
		if selected.Nullish() {
			return j.Value{}, fmt.Errorf("Unknown learn-eval recommendation: %s", requested)
		}
	} else {
		for _, rec := range recs.Items {
			if rec.Get("kind").Text == "promote" && rec.Get("targetType").Text == "blueprint" {
				selected = rec
				break
			}
		}
	}
	ids := j.Arr()
	for _, rec := range recs.Items {
		ids.Items = append(ids.Items, rec.Get("targetId"))
	}
	var selectedID = j.Value{Kind: j.Null}
	if !selected.Nullish() {
		selectedID = selected.Get("targetId")
	}
	return j.Obj(j.Field("sourceSessionId", report.Get("session").Get("sessionId")), j.Field("sourceGoal", report.Get("session").Get("goal")), j.Field("selectedRecommendationId", selectedID), j.Field("appliedRecommendationIds", ids), j.Field("appliedRecommendations", recs)), nil
}

func (h *Host) recoveryCommands(ctx context.Context, session string) ([]string, error) {
	if session == "" {
		return []string{}, nil
	}
	commands := []string{"aios learn-eval --session " + session, "aios orchestrate --session " + session + " --dispatch local --execute dry-run --format json", "aios hud --session " + session + " --preset full"}
	runtime := strings.ToLower(text16.TrimSpace(h.config.Context.Env["AIOS_SUBAGENT_CLIENT"]))
	provider := ""
	if runtime != "" && h.config.Registry != nil {
		var err error
		provider, _, err = h.config.Registry.FromRuntime(ctx, runtime)
		if err != nil {
			return nil, err
		}
	} else if turn.Member(runtime, turn.RuntimeIDs) {
		return nil, fmt.Errorf("canonical Execution runtime/provider registry view unavailable")
	}
	if provider != "" {
		workers, err := turn.Positive(h.config.Context.Env["AIOS_SUBAGENT_CONCURRENCY"])
		if err != nil {
			workers = 2
		}
		command := "aios team --resume " + session + " --retry-blocked --provider " + provider + " --workers " + j.Num(float64(workers)).JSString() + " --dry-run"
		commands = append(commands[:2], append([]string{command}, commands[2:]...)...)
	}
	return commands, nil
}

func (h *Host) prepareDefault(ctx context.Context, o application.Options, inspection workflow.PlanInspection) (application.Preparation, error) {
	details := &preparationState{}
	originalOptions := o
	prepared := application.Preparation{Options: o, Projection: map[string]any{}, Details: details}
	if o.Session != "" {
		if err := h.config.Context.Open(); err != nil {
			return prepared, err
		}
		report, err := learning.Build(ctx, h.config.Context.Data, o.Session, o.Limit, time.Now(), h.config.Registry)
		if err != nil {
			return prepared, err
		}
		details.learn = report
		overlay, err := overlayFor(report, o.Recommendation)
		if err != nil {
			return prepared, err
		}
		details.overlay = overlay
		prepared.Projection["learnEvalOverlay"] = overlay
		if !o.BlueprintExplicit {
			selected := text(overlay.Get("selectedRecommendationId"))
			if strings.HasPrefix(strings.ToLower(selected), "blueprint.") {
				o.Blueprint = strings.TrimPrefix(strings.ToLower(selected), "blueprint.")
			}
		}
		if !o.TaskExplicit {
			if goal := text(report.Get("session").Get("goal")); goal != "" {
				o.Task = goal
			}
		}
		if recs := overlay.Get("appliedRecommendations").Items; len(recs) > 0 {
			top := []string{}
			for _, rec := range recs[:min(3, len(recs))] {
				top = append(top, "["+rec.Get("kind").JSString()+"] "+rec.Get("targetId").JSString())
			}
			selected := text(overlay.Get("selectedRecommendationId"))
			if selected == "" {
				selected = "none"
			}
			context := "learn-eval overlay: session=" + overlay.Get("sourceSessionId").JSString() + "; selected=" + selected + "; top=" + strings.Join(top, ", ")
			if o.Context != "" {
				o.Context += " | " + context
			} else {
				o.Context = context
			}
		}
	}
	prepared.Options = o
	hindsight := details.learn.Get("signals").Get("dispatch").Get("hindsight")
	unstable := numeric(hindsight.Get("pairsAnalyzed")) > 0 && (numeric(hindsight.Get("repeatedBlockedTurns")) > 0 || numeric(hindsight.Get("regressions")) > 0)
	if o.Retry && unstable && o.Mode == "live" && !o.Force {
		commands, err := h.recoveryCommands(ctx, o.Resume)
		if err != nil {
			return prepared, err
		}
		counts := map[string]any{"pairsAnalyzed": numeric(hindsight.Get("pairsAnalyzed")), "repeatedBlockedTurns": numeric(hindsight.Get("repeatedBlockedTurns")), "regressions": numeric(hindsight.Get("regressions"))}
		message := "[guard] refusing live --retry-blocked for session " + o.Resume + ": dispatch hindsight pairs=" + hindsight.Get("pairsAnalyzed").JSString() + " repeatBlocked=" + hindsight.Get("repeatedBlockedTurns").JSString() + " regressions=" + hindsight.Get("regressions").JSString()
		first := "aios learn-eval --session " + o.Resume
		if len(commands) > 0 {
			first = commands[0]
		}
		suggestion := "Run: " + first + " (or retry with --dry-run / --force)"
		prepared.Guard = &application.Result{ExitCode: 1}
		if o.Format == "json" {
			prepared.Guard.Report = map[string]any{"schemaVersion": 1, "generatedAt": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), "kind": "guardrail.retry-blocked", "sessionId": o.Resume, "executionMode": o.Mode, "retryBlocked": true, "force": false, "dispatchHindsight": counts, "message": message + ". " + suggestion, "suggestedCommands": commands}
		} else if err = h.Warn(ctx, message+"\n"+suggestion+"\nSuggested:\n- "+strings.Join(commands[:min(4, len(commands))], "\n- ")); err != nil {
			return prepared, err
		}
		return prepared, nil
	}
	if o.Retry && unstable {
		prefix := ""
		if o.Force {
			prefix = "[warn] live --retry-blocked override (--force): session "
		} else if o.Mode != "live" {
			prefix = "[warn] --retry-blocked: session "
		}
		if prefix != "" {
			warning := prefix + o.Resume + " has unstable dispatch hindsight (pairs=" + hindsight.Get("pairsAnalyzed").JSString() + " repeatBlocked=" + hindsight.Get("repeatedBlockedTurns").JSString() + " regressions=" + hindsight.Get("regressions").JSString() + ")"
			if err := h.Warn(ctx, warning); err != nil {
				return prepared, err
			}
		}
	}
	contextPreparation, err := h.prepareContext(ctx, o, inspection)
	if err != nil {
		return prepared, err
	}
	details.context = contextPreparation
	prepared.Context = contextPreparation.report
	rawPolicy := pg.BuildPolicy(details.learn, details.overlay, nil, nil, false, "", true)
	preflight, err := h.preflight(ctx, o, rawPolicy)
	if err != nil {
		return prepared, err
	}
	details.preflight = preflight
	if preflight != nil {
		for _, result := range preflight.Results {
			if (result.Runner == "quality-gate" || result.Runner == "orchestrate") && result.Status != "skipped" && o.Session != "" {
				details.learn, err = learning.Build(ctx, h.config.Context.Data, o.Session, o.Limit, time.Now(), h.config.Registry)
				if err != nil {
					return prepared, err
				}
				break
			}
		}
	}
	preflightPolicy := pg.BuildPolicy(details.learn, details.overlay, nil, nil, false, "", true)
	if preflightPolicy == nil {
		preflightPolicy = rawPolicy
	}
	effective := pg.ReleaseGuard(pg.EffectivePolicy(preflightPolicy, preflight, details.learn), preflight)
	items := o.WorkItems
	if len(items) == 0 {
		items = planTaskItems(contextPreparation.planTasks)
	}
	plan, err := dag.Blueprint(dag.BlueprintJSON, o.Blueprint, o.Task, o.Context, items)
	if err != nil {
		return prepared, err
	}
	plan.Serial = effective != nil && effective.Parallelism == "serial-only"
	plan.RuntimeClient = o.Client
	if plan.RuntimeClient == "" {
		plan.RuntimeClient = text16.TrimSpace(h.config.Context.Env["AIOS_SUBAGENT_CLIENT"])
	}
	plan.ExecutionContext, err = contextBytes(contextPreparation)
	if err != nil {
		return prepared, err
	}
	plan.HasOverlay = !details.overlay.Nullish()
	dispatch, err := dag.LocalPlan(plan)
	if err != nil {
		return prepared, err
	}
	if err = application.ConfigurePhaseExecutor(&dispatch, o.PhaseExecutor); err != nil {
		return prepared, err
	}
	if h.config.ModelClients != nil {
		for n, job := range dispatch.Jobs {
			if job.Type != "phase" {
				continue
			}
			for _, phase := range plan.Phases {
				if job.PhaseID == nil || phase.ID != *job.PhaseID {
					continue
				}
				route, err := routing.Role(ctx, phase.Role, phase.Label+": "+phase.Responsibility+" "+phase.Ownership, h.config.Context.Env, h.config.ModelClients)
				if err != nil {
					return prepared, err
				}
				dispatch.Jobs[n].Launch.ModelRouting, err = j.Stringify(route, 0)
				if err != nil {
					return prepared, err
				}
			}
		}
	}
	ids, definitions, err := application.ExecutorMetadata(dispatch.Jobs)
	if err != nil {
		return prepared, err
	}
	dispatch.Executors, dispatch.ExecutorDetails = &ids, &definitions
	if o.Retry {
		session := o.Resume
		if session == "" {
			session = o.Session
		}
		relative, err := filepath.Rel(h.config.Context.Data.WorkspaceRoot, filepath.Join(h.config.Context.Data.SessionPaths(session).Dir, "artifacts"))
		if err != nil {
			return prepared, err
		}
		replay, err := state.LoadReplayDocument(filepath.Join(h.config.Context.Data.SessionPaths(session).Dir, "artifacts"), filepath.ToSlash(relative))
		if err != nil {
			return prepared, err
		}
		if replay.Nullish() {
			return prepared, fmt.Errorf("No blocked dispatch artifact found for session: %s", session)
		}
		if o.Dispatch != "local" {
			return prepared, fmt.Errorf("--retry-blocked requires --dispatch local")
		}
		raw, err := text16.Marshal(dispatch)
		if err != nil {
			return prepared, err
		}
		document, err := j.Parse(raw)
		if err != nil {
			return prepared, err
		}
		projected, err := state.ApplyReplayDocument(document, replay)
		if err != nil {
			return prepared, err
		}
		view := projected.Get("replay")
		if !view.Get("enabled").Bool {
			return prepared, fmt.Errorf("Cannot apply --retry-blocked for session %s: %s", session, view.Get("reason").JSString())
		}
		// Runtime consumes its typed scheduling view. The report retains the full
		// source document, including empty seeds and open historical output fields.
		raw, err = j.Stringify(projected.Get("dispatchPlan"), 0)
		if err != nil {
			return prepared, err
		}
		if err = text16.Unmarshal(raw, &dispatch); err != nil {
			return prepared, err
		}
		prepared.Projection["dispatchPlan"] = projected.Get("dispatchPlan")
		view.Set("sessionId", j.Str(session))
		prepared.Projection["retryReplay"] = view
		details.replayArtifact = text(replay.Get("artifactPath"))
	}
	if o.Preflight == "auto" {
		planEvidence, err := pg.PlanReadiness(h.config.Context.Workspace, o.PlanPath, time.Now())
		if err != nil {
			return prepared, err
		}
		readiness := pg.MergeReadiness(planEvidence, pg.OwnershipReadiness(dispatch, time.Now()))
		prepared.Readiness = readiness.Verdict
		prepared.Projection["readiness"] = readiness
	}
	prepared.Plan, prepared.Dispatch = plan, &dispatch
	if o.Mode == "live" {
		if !o.WorkCommand && !truthyEnv(h.config.Context.Env["AIOS_EXECUTE_LIVE"]) {
			prepared.RuntimeError = "Live execution is disabled by default. Set AIOS_EXECUTE_LIVE=1 to opt in."
		} else {
			prepared.Simulated = truthyEnv(h.config.Context.Env["AIOS_SUBAGENT_SIMULATE"])
		}
	}
	if o.Dispatch == "none" {
		prepared.Dispatch = nil
	}
	prepared.Projection["dispatchPolicy"], prepared.Projection["dispatchPreflight"], prepared.Projection["effectiveDispatchPolicy"] = rawPolicy, preflight, effective
	if o.Mode == "live" && !(prepared.Readiness == "blocked" && !o.Force) {
		raw, err := text16.Marshal(dispatch)
		if err != nil {
			return prepared, err
		}
		document, err := j.Parse(raw)
		if err != nil {
			return prepared, err
		}
		raw, err = text16.Marshal(originalOptions)
		if err != nil {
			return prepared, err
		}
		options, err := j.Parse(raw)
		if err != nil {
			return prepared, err
		}
		guard := p.CapabilityGuard(p.Capabilities(document, "live", "subagent-runtime", time.Now()), options, h.config.Context.Env, time.Now())
		if !guard.Nullish() {
			var report map[string]any
			if o.Format == "json" {
				raw, err := j.Stringify(guard, 0)
				if err != nil {
					return prepared, err
				}
				if err = text16.Unmarshal(raw, &report); err != nil {
					return prepared, err
				}
			} else if err = h.Warn(ctx, p.CapabilityWarning(guard)); err != nil {
				return prepared, err
			}
			prepared.Guard = &application.Result{ExitCode: 1, Report: report}
		}
	}
	return prepared, nil
}
