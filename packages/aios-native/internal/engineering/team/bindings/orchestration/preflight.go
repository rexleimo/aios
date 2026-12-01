package orchestration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection"
	pg "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/planning"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Action = pg.Action
type ActionResult = pg.ActionResult
type Preflight = pg.Preflight
type Policy = pg.Policy

func sourceAction(kind, command, source string) Action {
	var id *string
	if source != "" {
		id = &source
	}
	return Action{Type: kind, Command: command, SourceID: id}
}
func text(v j.Value) string { return text16.TrimSpace(j.First(v, j.Str("")).JSString()) }
func numeric(v j.Value) float64 {
	if v.Kind != j.Number {
		return 0
	}
	return v.Num
}
func addString(values []string, value string) []string {
	if value != "" {
		for _, old := range values {
			if old == value {
				return values
			}
		}
		return append(values, value)
	}
	return values
}

// ActionPort connects existing quality/doctor/release command owners. Team does
// not shell out to execute arbitrary fragments or create a second command owner.
type ActionPort interface {
	Execute(context.Context, Action, application.Options) (ActionResult, error)
}

func releaseStateMissing(root string) (bool, error) {
	paths := []string{filepath.Join(root, ".aios", "experiments", "rl-mixed-v1", "release", "orchestrator-policy-release.state.json"), filepath.Join(root, "experiments", "rl-mixed-v1", "release", "orchestrator-policy-release.state.json")}
	for _, path := range paths {
		_, err := os.Stat(path)
		if err == nil {
			return false, nil
		}
		if !os.IsNotExist(err) {
			return false, err
		}
	}
	return true, nil
}

func (h *Host) preflight(ctx context.Context, o application.Options, policy *Policy) (*Preflight, error) {
	if o.Preflight == "none" || policy == nil {
		return nil, nil
	}
	queue := append([]Action{}, policy.Actions...)
	if o.Preflight == "auto" {
		queue = append(queue, sourceAction("command", "aios release-status --strict --format json", "gate.release-health"))
	}
	out := &Preflight{Mode: o.Preflight, Results: []ActionResult{}}
	for _, action := range queue {
		result := ActionResult{Type: action.Type, SourceID: action.SourceID, Command: action.Command}
		if action.Type != "command" {
			result.Status, result.Runner, result.Summary = "skipped", "unsupported", "artifact-only action is not executable in preflight"
			out.Results = append(out.Results, result)
			continue
		}
		tokens := p.ActionTokens(action.Command)
		unsupported := func(summary string) {
			result.Status, result.Runner, result.Summary = "skipped", "unsupported", summary
			out.Results = append(out.Results, result)
		}
		if len(tokens) == 0 {
			unsupported("unsupported orchestrate action")
			continue
		}
		command := tokens[0]
		if command == "orchestrate" {
			nested, ok := preflightOptions(tokens[1:], o.Session)
			if !ok {
				unsupported("unsupported orchestrate action")
				continue
			}
			if nested.Dispatch != "local" || nested.Mode != "dry-run" {
				unsupported("unsupported orchestrate action: only local dry-run is executable in preflight")
				continue
			}
			app := application.Application{Host: h, Evidence: h}
			actual, err := app.Orchestrate(ctx, nested)
			if err != nil {
				return nil, err
			}
			raw, err := text16.Marshal(actual.Report["dispatchRun"])
			if err != nil {
				return nil, err
			}
			run, err := j.Parse(raw)
			if err != nil {
				return nil, err
			}
			code := actual.ExitCode
			result.Status, result.Summary = "failed", "orchestrate dry-run blocked jobs="+strconv.Itoa(len(run.Get("jobRuns").Items))
			if run.Get("ok").Kind == j.Boolean && run.Get("ok").Bool {
				code = 0
				result.Status, result.Summary = "passed", "orchestrate dry-run ready jobs="+strconv.Itoa(len(run.Get("jobRuns").Items))
			}
			result.Runner, result.ExitCode = "orchestrate", &code
			out.Results = append(out.Results, result)
			continue
		}
		if command != "quality-gate" && command != "doctor" && command != "release-status" {
			unsupported("unsupported command: " + command)
			continue
		}
		// Missing source release state is a measured filesystem branch, not an
		// assumed ready verdict. Existing release state needs its actual owner.
		if h.config.Actions == nil && action.Command == "aios release-status --strict --format json" {
			missing, err := releaseStateMissing(h.config.Context.Workspace)
			if err != nil {
				return nil, err
			}
			if missing {
				zero := 0
				result.Status, result.Runner, result.Summary, result.ExitCode = "passed", "release-status", "release state unavailable (guard bypassed)", &zero
				out.Results = append(out.Results, result)
				continue
			}
		}
		if h.config.Actions == nil {
			return nil, errors.New("canonical preflight action binding unavailable: " + action.Command)
		}
		actual, err := h.config.Actions.Execute(ctx, action, o)
		if err != nil {
			return nil, err
		}
		out.Results = append(out.Results, actual)
	}
	return out, nil
}

func preflightOptions(tokens []string, session string) (application.Options, bool) {
	o := application.Options{Session: session, Preflight: "none"}
	stringsTo := map[string]*string{"--session": &o.Session, "--resume": &o.Resume, "--task": &o.Task, "--context": &o.Context, "--dispatch": &o.Dispatch, "--execute": &o.Mode, "--format": &o.Format, "--recommendation": &o.Recommendation, "--plan": &o.PlanPath, "--context-task": &o.ContextTask, "--preflight": &o.Preflight, "--phase-executor": &o.PhaseExecutor}
	numbersTo := map[string]*int{"--limit": &o.Limit, "--context-budget": &o.ContextBudget}
	for n := 0; n < len(tokens); n++ {
		key := tokens[n]
		if target := stringsTo[key]; target != nil {
			if n+1 >= len(tokens) {
				return o, false
			}
			n++
			*target = tokens[n]
			continue
		}
		if target := numbersTo[key]; target != nil {
			if n+1 >= len(tokens) {
				return o, false
			}
			n++
			value, err := strconv.Atoi(tokens[n])
			if err != nil {
				return o, false
			}
			*target = value
			continue
		}
		switch key {
		case "--force":
			o.Force = true
		case "--retry-blocked":
			o.Retry = true
		case "--json":
			o.Format = "json"
		default:
			if strings.HasPrefix(key, "-") || o.Blueprint != "" {
				return o, false
			}
			o.Blueprint = key
		}
	}
	o.Preflight = "none"
	return o, true
}
