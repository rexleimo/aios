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
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func cloneObject(value j.Value) j.Value {
	out := j.Obj()
	for _, key := range value.Keys() {
		out.Set(key, value.Get(key))
	}
	return out
}
func strictTrue(value j.Value) bool { return value.Kind == j.Boolean && value.Bool }
func suggested(session, provider string, dispatch, candidate, hindsight j.Value, team bool) j.Value {
	out := j.Arr()
	if session == "" {
		return out
	}
	add := func(value string) { out.Items = append(out.Items, j.Str(value)) }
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
func (o *Operations) HUD(ctx context.Context, raw j.Value) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	if o.Registry == nil {
		return j.Value{}, errors.New("canonical Team operations provider registry binding unavailable")
	}
	provider := strings.ToLower(text(raw.Get("provider")))
	agent := ""
	if provider != "" {
		info, err := o.Registry.Provider(ctx, provider)
		if err != nil {
			return j.Value{}, err
		}
		if info.Agent == "" {
			provider = ""
		} else {
			agent = info.Agent
		}
	}
	if o.Context == nil {
		return j.Value{}, errors.New("canonical ContextDB operations path owner unavailable")
	}
	if err := o.Context.Open(); err != nil {
		return j.Value{}, err
	}
	data := o.Context.Data
	selection, err := o.selectSession(ctx, data, text(raw.Get("sessionId")), provider, agent)
	if err != nil {
		return j.Value{}, err
	}
	selected := j.Obj(j.Field("sessionId", j.Str(selection.Session)), j.Field("provider", j.Str(selection.Provider)), j.Field("agent", j.Str(selection.Agent)), j.Field("source", j.Str(selection.Source)))
	out := j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("generatedAt", j.Str(o.clock().UTC().Format("2006-01-02T15:04:05.000Z"))), j.Field("selection", selected))
	if selection.Session == "" {
		for _, key := range []string{"session", "sessionState", "latestCheckpoint", "latestDispatch", "latestHarnessRun", "harnessControl"} {
			out.Set(key, j.Value{Kind: j.Null})
		}
		out.Set("harnessSuggestedCommands", j.Arr())
		out.Set("latestSkillCandidate", j.Value{Kind: j.Null})
		out.Set("recentSkillCandidates", j.Arr())
		out.Set("latestQualityGate", j.Value{Kind: j.Null})
		out.Set("suggestedCommands", j.Arr())
		out.Set("warnings", j.Arr(j.Str("No ContextDB sessions found in this repo.")))
		if strictTrue(raw.Get("watchdog")) {
			out.Set("watchdog", j.Value{Kind: j.Null})
		}
		return out, nil
	}
	paths := data.SessionPaths(selection.Session)
	meta := o.files.JSON(paths.Meta)
	fast := strictTrue(raw.Get("fast"))
	state, checkpoint := j.Value{Kind: j.Null}, j.Value{Kind: j.Null}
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
			return j.Value{}, err
		}
	}
	selected.Set("agent", j.Str(actualAgent))
	selected.Set("provider", j.Str(effective))
	out.Set("selection", selected)
	summary, err := o.dispatchSummary(ctx, data, selection.Session, effective, meta, !fast)
	if err != nil {
		return j.Value{}, err
	}
	dispatch := summary.Get("latestDispatch")
	if dispatch.Truthy() {
		dispatch = cloneObject(dispatch)
		dispatch.Set("provider", j.Str(effective))
	}
	candidate, recent, err := o.candidateArtifacts(ctx, data, selection.Session, int(number(raw.Get("skillCandidateLimit"))))
	if err != nil {
		return j.Value{}, err
	}
	ledger := journal.Store{SessionDir: paths.Dir, Session: selection.Session, WorkspaceRoot: data.WorkspaceRoot, Now: o.Now}
	journalPaths := ledger.Paths()
	harness := journal.ReadJSON(journalPaths["summaryPath"])
	if harness.Truthy() {
		harness, err = journal.SourceSummary(harness, o.clock())
		if err != nil {
			return j.Value{}, err
		}
	} else {
		harness = j.Value{Kind: j.Null}
	}
	control := journal.SourceControl(j.Str(selection.Session), journal.ReadJSON(journalPaths["controlPath"]), o.clock())
	harnessCommands := j.Arr()
	if object(harness) {
		harnessCommands.Items = append(harnessCommands.Items, j.Str("aios harness status --session "+selection.Session+" --json"))
		if text(harness.Get("status")) != "done" {
			harnessCommands.Items = append(harnessCommands.Items, j.Str("aios harness resume --session "+selection.Session), j.Str("aios harness stop --session "+selection.Session))
		}
	}
	warnings := j.Arr()
	if !meta.Truthy() {
		warnings.Items = append(warnings.Items, j.Str("Session meta.json missing or unreadable."))
	}
	if !fast && !checkpoint.Truthy() {
		warnings.Items = append(warnings.Items, j.Str("No checkpoints found for this session yet."))
	}
	if !dispatch.Truthy() && !harness.Truthy() {
		warnings.Items = append(warnings.Items, j.Str("No dispatch artifact found for this session yet."))
	}
	hindsight, fix := summary.Get("dispatchHindsight"), summary.Get("dispatchFixHint")
	commands := j.Arr()
	if !fast {
		info, err := o.Registry.Provider(ctx, effective)
		if err != nil {
			return j.Value{}, err
		}
		commands = suggested(selection.Session, effective, dispatch, candidate, hindsight, info.TeamSupported)
	}
	for _, entry := range []j.Member{j.Field("session", meta), j.Field("sessionState", state), j.Field("latestCheckpoint", checkpoint), j.Field("latestDispatch", dispatch), j.Field("latestHarnessRun", harness), j.Field("harnessControl", control), j.Field("harnessSuggestedCommands", harnessCommands), j.Field("latestSkillCandidate", candidate), j.Field("recentSkillCandidates", j.Arr(recent...)), j.Field("latestQualityGate", summary.Get("latestQualityGate")), j.Field("dispatchHindsight", hindsight), j.Field("dispatchFixHint", fix), j.Field("suggestedCommands", commands), j.Field("warnings", warnings)} {
		out.Set(entry.Key, entry.Value)
	}
	if strictTrue(raw.Get("watchdog")) {
		if o.Watchdog == nil {
			return j.Value{}, errors.New("canonical Team watchdog observations binding unavailable")
		}
		watchdog, err := o.Watchdog(ctx, j.Obj(j.Field("sessionId", j.Str(selection.Session)), j.Field("provider", j.Str(effective)), j.Field("nowMs", j.Coalesce(raw.Get("nowMs"), j.Value{Kind: j.Null}))))
		if err != nil {
			return j.Value{}, err
		}
		out.Set("watchdog", watchdog)
	}
	return out, nil
}

func (o *Operations) Status(ctx context.Context, raw j.Value) (application.OperationResult, error) {
	return o.StatusWithLoop(ctx, raw, o.WatchLoop)
}

func (o *Operations) StatusWithLoop(ctx context.Context, raw j.Value, loop status.Loop) (application.OperationResult, error) {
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
	raw.Set("provider", j.Str(provider))
	result, err := status.Run(ctx, raw, status.Config{Read: o.HUD, Loop: loop, Watchdog: o.Watchdog, Now: o.Now, Env: o.Context.Env, Export: func(ctx context.Context, state, options j.Value) (j.Value, error) {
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
		notices := []j.Value{}
		for _, line := range strings.Split(text16.DecodeUTF8(raw), "\n") {
			value, err := j.Parse([]byte(line))
			if err == nil && value.Get("type").Text == "worker_died" {
				notices = append(notices, value)
			}
		}
		if len(notices) == 0 {
			return "", nil
		}
		latest := notices[len(notices)-1]
		return "Death notices: count=" + j.Num(float64(len(notices))).JSString() + " latest=" + j.First(latest.Get("agent_id"), j.Str("?")).JSString() + " reason=" + j.First(latest.Get("reason"), j.Str("?")).JSString() + " at=" + j.First(latest.Get("timestamp"), j.Str("?")).JSString(), nil
	}})
	return application.OperationResult{ExitCode: result.ExitCode, Result: result.Result, Output: result.Output}, err
}
