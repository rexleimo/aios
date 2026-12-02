package views

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/status"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func cloneObject(value p.Value) p.Value {
	out := p.Obj()
	for _, key := range value.Keys() {
		out.Set(key, value.Get(key))
	}
	return out
}
func strictTrue(value p.Value) bool { return value.Kind == p.BoolKind && value.Bool }
func suggested(session, provider string, dispatch, candidate, hindsight p.Value, team bool) p.Value {
	out := p.Arr()
	if session == "" {
		return out
	}
	add := func(value string) { out.Items = append(out.Items, p.Str(value)) }
	add("aios orchestrate --session " + session + " --dispatch local --execute dry-run")
	add("aios learn-eval --session " + session)
	if number(hindsight.Get("regressions")) > 0 || number(hindsight.Get("repeatedBlockedTurns")) > 0 {
		add("aios doctor")
	}
	if dispatch.Get("blockedJobs").Num > 0 && team {
		add("aios team --resume " + session + " --retry-blocked --provider " + provider + " --workers 2 --dry-run")
	}
	if draft := text(candidate.Get("sourceDraftTargetId")); draft != "" {
		add("aios learn-eval --session " + session + " --apply-draft " + draft + " --apply-dry-run")
	}
	return out
}
func (o *Operations) HUD(ctx context.Context, raw p.Value) (p.Value, error) {
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	if o.Registry == nil {
		return p.Value{}, errors.New("canonical Team operations provider registry binding unavailable")
	}
	provider := strings.ToLower(text(raw.Get("provider")))
	agent := ""
	if provider != "" {
		info, err := o.Registry.Provider(ctx, provider)
		if err != nil {
			return p.Value{}, err
		}
		if info.Agent == "" {
			provider = ""
		} else {
			agent = info.Agent
		}
	}
	if o.Context == nil {
		return p.Value{}, errors.New("canonical ContextDB operations path owner unavailable")
	}
	if err := o.Context.Open(); err != nil {
		return p.Value{}, err
	}
	data := o.Context.Data
	selection, err := o.selectSession(ctx, data, text(raw.Get("sessionId")), provider, agent)
	if err != nil {
		return p.Value{}, err
	}
	selected := p.Obj(p.Field("sessionId", p.Str(selection.Session)), p.Field("provider", p.Str(selection.Provider)), p.Field("agent", p.Str(selection.Agent)), p.Field("source", p.Str(selection.Source)))
	out := p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("generatedAt", p.Str(o.clock().UTC().Format("2006-01-02T15:04:05.000Z"))), p.Field("selection", selected))
	if selection.Session == "" {
		for _, key := range []string{"session", "sessionState", "latestCheckpoint", "latestDispatch", "latestHarnessRun", "harnessControl"} {
			out.Set(key, p.Null())
		}
		out.Set("harnessSuggestedCommands", p.Arr())
		out.Set("latestSkillCandidate", p.Null())
		out.Set("recentSkillCandidates", p.Arr())
		out.Set("latestQualityGate", p.Null())
		out.Set("suggestedCommands", p.Arr())
		out.Set("warnings", p.Arr(p.Str("No ContextDB sessions found in this repo.")))
		if strictTrue(raw.Get("watchdog")) {
			out.Set("watchdog", p.Null())
		}
		return out, nil
	}
	paths := data.SessionPaths(selection.Session)
	meta := o.files.JSON(paths.Meta)
	fast := strictTrue(raw.Get("fast"))
	state, checkpoint := p.Null(), p.Null()
	if !fast {
		state = o.files.JSON(paths.State)
		checkpoint = o.files.Tail(paths.Checkpoints, 1000000, false)
	}
	actualAgent := text(meta.Get("agent"))
	if actualAgent == "" {
		actualAgent = selection.Agent
	}
	effective := selection.Provider
	if effective == "" {
		effective, _, err = o.Registry.FromRuntime(ctx, actualAgent)
		if err != nil {
			return p.Value{}, err
		}
	}
	selected.Set("agent", p.Str(actualAgent))
	selected.Set("provider", p.Str(effective))
	out.Set("selection", selected)
	summary, err := o.dispatchSummary(ctx, data, selection.Session, effective, meta, !fast)
	if err != nil {
		return p.Value{}, err
	}
	dispatch := summary.Get("latestDispatch")
	if dispatch.Truthy() {
		dispatch = cloneObject(dispatch)
		dispatch.Set("provider", p.Str(effective))
	}
	candidate, recent, err := o.candidateArtifacts(ctx, data, selection.Session, int(number(raw.Get("skillCandidateLimit"))))
	if err != nil {
		return p.Value{}, err
	}
	ledger := journal.Store{SessionDir: paths.Dir, Session: selection.Session, WorkspaceRoot: data.WorkspaceRoot, Now: o.Now}
	journalPaths := ledger.Paths()
	harness := journal.ReadJSON(journalPaths["summaryPath"])
	if harness.Truthy() {
		harness, err = journal.SourceSummary(harness, o.clock())
		if err != nil {
			return p.Value{}, err
		}
	} else {
		harness = p.Null()
	}
	control := journal.SourceControl(p.Str(selection.Session), journal.ReadJSON(journalPaths["controlPath"]), o.clock())
	harnessCommands := p.Arr()
	if object(harness) {
		harnessCommands.Items = append(harnessCommands.Items, p.Str("aios harness status --session "+selection.Session+" --json"))
		if text(harness.Get("status")) != "done" {
			harnessCommands.Items = append(harnessCommands.Items, p.Str("aios harness resume --session "+selection.Session), p.Str("aios harness stop --session "+selection.Session))
		}
	}
	warnings := p.Arr()
	if !meta.Truthy() {
		warnings.Items = append(warnings.Items, p.Str("Session meta.json missing or unreadable."))
	}
	if !fast && !checkpoint.Truthy() {
		warnings.Items = append(warnings.Items, p.Str("No checkpoints found for this session yet."))
	}
	if !dispatch.Truthy() && !harness.Truthy() {
		warnings.Items = append(warnings.Items, p.Str("No dispatch artifact found for this session yet."))
	}
	hindsight, fix := summary.Get("dispatchHindsight"), summary.Get("dispatchFixHint")
	commands := p.Arr()
	if !fast {
		info, err := o.Registry.Provider(ctx, effective)
		if err != nil {
			return p.Value{}, err
		}
		commands = suggested(selection.Session, effective, dispatch, candidate, hindsight, info.TeamSupported)
	}
	for _, entry := range []p.Member{p.Field("session", meta), p.Field("sessionState", state), p.Field("latestCheckpoint", checkpoint), p.Field("latestDispatch", dispatch), p.Field("latestHarnessRun", harness), p.Field("harnessControl", control), p.Field("harnessSuggestedCommands", harnessCommands), p.Field("latestSkillCandidate", candidate), p.Field("recentSkillCandidates", p.Arr(recent...)), p.Field("latestQualityGate", summary.Get("latestQualityGate")), p.Field("dispatchHindsight", hindsight), p.Field("dispatchFixHint", fix), p.Field("suggestedCommands", commands), p.Field("warnings", warnings)} {
		out.Set(entry.Key, entry.Value)
	}
	if strictTrue(raw.Get("watchdog")) {
		if o.Watchdog == nil {
			return p.Value{}, errors.New("canonical Team watchdog observations binding unavailable")
		}
		watchdog, err := o.Watchdog(ctx, p.Obj(p.Field("sessionId", p.Str(selection.Session)), p.Field("provider", p.Str(effective)), p.Field("nowMs", p.Coalesce(raw.Get("nowMs"), p.Null()))))
		if err != nil {
			return p.Value{}, err
		}
		out.Set("watchdog", watchdog)
	}
	return out, nil
}

func (o *Operations) Status(ctx context.Context, raw p.Value) (application.OperationResult, error) {
	return o.StatusWithLoop(ctx, raw, o.WatchLoop)
}

func (o *Operations) StatusWithLoop(ctx context.Context, raw p.Value, loop status.Loop) (application.OperationResult, error) {
	if err := ctx.Err(); err != nil {
		return application.OperationResult{}, err
	}
	provider, _, err := o.provider(ctx, raw.Get("provider"))
	if err != nil {
		return application.OperationResult{}, err
	}
	if o.Context == nil {
		return application.OperationResult{}, errors.New("canonical ContextDB operations path owner unavailable")
	}
	raw = cloneObject(raw)
	raw.Set("provider", p.Str(provider))
	result, err := status.Run(ctx, raw, status.Config{Read: o.HUD, Loop: loop, Watchdog: o.Watchdog, Now: o.Now, Env: o.Context.Env, Export: func(ctx context.Context, state, options p.Value) (p.Value, error) {
		options = cloneObject(options)
		options.Set("limit", options.Get("skillCandidateLimit"))
		return (reporting.CandidateExporter{Root: o.Context.Data.WorkspaceRoot, Now: o.Now}).Export(ctx, state, options)
	}, DeathNotices: func(ctx context.Context, session string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if session == "" {
			return "", nil
		}
		raw, err := os.ReadFile(filepath.Join(o.Context.Data.SessionPaths(session).Dir, "death-notices.jsonl"))
		if err != nil {
			return "", nil
		}
		notices := []p.Value{}
		for _, line := range strings.Split(string(raw), "\n") {
			value, err := p.Parse([]byte(line))
			if err == nil && value.Get("type").Text == "worker_died" {
				notices = append(notices, value)
			}
		}
		if len(notices) == 0 {
			return "", nil
		}
		latest := notices[len(notices)-1]
		return "Death notices: count=" + p.Num(float64(len(notices))).String() + " latest=" + p.First(latest.Get("agent_id"), p.Str("?")).String() + " reason=" + p.First(latest.Get("reason"), p.Str("?")).String() + " at=" + p.First(latest.Get("timestamp"), p.Str("?")).String(), nil
	}})
	return application.OperationResult{ExitCode: result.ExitCode, Result: result.Result, Output: result.Output}, err
}
