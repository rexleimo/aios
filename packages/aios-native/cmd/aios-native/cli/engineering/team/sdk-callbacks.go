package team

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	teamdomain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/status"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type callbackPhases struct{ relay *callbackRelay }

func (p callbackPhases) ExecutePhase(ctx context.Context, plan dag.Plan, job dag.Job, phase dag.Phase, deps []dag.Run) (dag.Run, error) {
	var run dag.Run
	err := p.relay.call(ctx, "phase", map[string]any{"plan": plan, "job": job, "phase": phase, "dependencyRuns": deps}, &run)
	return run, err
}

type callbackSnapshots struct{ relay *callbackRelay }

func (s callbackSnapshots) Snapshot(ctx context.Context, job dag.Job, phase dag.Phase) error {
	return s.relay.call(ctx, "snapshot", map[string]any{"job": job, "phase": phase}, nil)
}

type callbackSpeakers struct{ relay *callbackRelay }

func (s callbackSpeakers) Spawn(ctx context.Context, input groupchat.SpawnInput) (groupchat.Response, error) {
	var response struct {
		ExitCode int             `json:"exitCode"`
		Handoff  json.RawMessage `json:"handoff"`
		Raw      string          `json:"rawOutput"`
		Elapsed  int64           `json:"elapsedMs"`
		Routing  any             `json:"modelRouting"`
		Error    string          `json:"error"`
	}
	err := s.relay.call(ctx, "speaker", input, &response)
	if err != nil {
		return groupchat.Response{}, err
	}
	result := groupchat.Response{ExitCode: response.ExitCode, Raw: response.Raw, Elapsed: response.Elapsed, Routing: response.Routing, Error: response.Error}
	if len(response.Handoff) > 0 && string(response.Handoff) != "null" {
		value, err := p.Parse(response.Handoff)
		if err != nil {
			return result, err
		}
		handoff := dag.NormalizeHandoff(value)
		result.Handoff = &handoff
	}
	return result, nil
}

func callbackOperation(ctx context.Context, relay *callbackRelay, op string, raw json.RawMessage, app teamdomain.Application) (any, error) {
	switch op {
	case "team-status":
		owner, ok := app.Operations.(interface {
			StatusWithLoop(context.Context, p.Value, status.Loop) (application.OperationResult, error)
		})
		if !ok {
			return nil, fmt.Errorf("canonical Team streaming status operations host unavailable")
		}
		value, err := p.Parse(raw)
		if err != nil {
			return nil, err
		}
		result, err := owner.StatusWithLoop(ctx, value, status.StreamLoop{Port: callbackStatus{relay}})
		if err != nil {
			return nil, err
		}
		return p.Obj(p.Field("exitCode", p.Num(float64(result.ExitCode)))), nil
	case "persist-harness-iteration":
		return persistenceSDK(ctx, relay, raw)
	case "todo-enforcer-loop":
		v, err := p.Parse(raw)
		if err != nil {
			return nil, err
		}
		in := operations.EnforcerInput{Root: v.Get("rootDir").Text, Options: v.Get("options")}
		if n := v.Get("nowMs"); n.Kind == p.NumberKind {
			in.Now = func() time.Time { return time.UnixMilli(int64(n.Num)) }
		}
		return operations.RunEnforcer(ctx, in, callbackEnforcer{relay})
	case "harness-loop":
		var in struct {
			Options       lifecycle.Options `json:"options"`
			Root          string            `json:"rootDir"`
			SessionDir    string            `json:"sessionDir"`
			Now           *int64            `json:"nowMs"`
			Hooks         bool              `json:"hooks"`
			ObserveWrites bool              `json:"observeWrites"`
		}
		in.Options.MaxIterations = 20
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		if in.Options.MaxIterations < 1 {
			in.Options.MaxIterations = 1
		}
		value, err := p.Parse(raw)
		if err != nil {
			return nil, err
		}
		pacing := value.Get("options").Get("pacing")
		if in.Options.Pacing != nil {
			in.Options.Pacing.Quota = scheduling.DefaultQuota()
			in.Options.Pacing.Cadence = scheduling.DefaultCadence()
			for _, entry := range []struct {
				key    string
				output any
			}{{"quota", &in.Options.Pacing.Quota}, {"cadence", &in.Options.Pacing.Cadence}} {
				v := pacing.Get(entry.key)
				if v.Kind != p.ObjectKind {
					continue
				}
				if entry.key == "quota" {
					in.Options.Pacing.Quota.Enabled = true
				} else {
					in.Options.Pacing.Cadence.Enabled = true
				}
				bytes, err := v.RawJSON()
				if err != nil {
					return nil, err
				}
				if err = json.Unmarshal(bytes, entry.output); err != nil {
					return nil, err
				}
			}
		}
		if in.Root == "" || in.Options.Session == "" {
			return nil, fmt.Errorf("harness-loop rootDir and sessionId are required")
		}
		if in.SessionDir == "" {
			owner, err := contextstore.Open(contextstore.Config{Workspace: in.Root})
			if err != nil {
				return nil, err
			}
			in.SessionDir = owner.SessionPaths(in.Options.Session).Dir
		}
		port := &callbackHarness{relay: relay}
		var clock lifecycle.Clock = lifecycle.RealClock{}
		if in.Now != nil {
			clock = &callbackClock{port: port, now: time.UnixMilli(*in.Now)}
		}
		store := journal.Store{SessionDir: in.SessionDir, Session: in.Options.Session, WorkspaceRoot: in.Root, Now: clock.Now}
		if in.ObserveWrites {
			store.Before = func(op string) error {
				return port.call(context.WithoutCancel(ctx), "before-write", map[string]any{"operation": op}, nil)
			}
		}
		deps := lifecycle.Dependencies{Store: store, Turns: port, Context: port, Host: port, Clock: clock}
		if in.Hooks {
			deps.Hooks = port
		}
		return lifecycle.Run(ctx, in.Options, deps)
	case "dispatch-jobs":
		var in struct {
			Plan        dag.Plan     `json:"plan"`
			Dispatch    dag.Dispatch `json:"dispatchPlan"`
			Concurrency int          `json:"concurrency"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		scheduler := dag.Scheduler{Phases: callbackPhases{relay}}
		if relay.registered["snapshot"] {
			scheduler.Snapshots = callbackSnapshots{relay}
		}
		if in.Concurrency <= 0 {
			in.Concurrency = 3
		}
		return scheduler.Run(ctx, in.Plan, in.Dispatch, in.Concurrency)
	case "groupchat":
		var in struct {
			Plan      dag.Plan                         `json:"plan"`
			Config    groupchat.Config                 `json:"config"`
			Root      string                           `json:"rootDir"`
			Systems   map[string]groupchat.SystemInput `json:"systems"`
			Delivered string                           `json:"deliveredContext"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		if in.Root == "" {
			return nil, fmt.Errorf("groupchat rootDir is required")
		}
		return groupchat.Run(ctx, in.Plan, in.Config, in.Root, groupchat.ManagedSpeaker{Spawn: callbackSpeakers{relay}, Compression: bindings.OuterCompression{}, Systems: in.Systems, Items: in.Plan.WorkItems, Delivered: in.Delivered})
	default:
		return nil, fmt.Errorf("operation does not support collaboration callbacks: %s", op)
	}
}

type callbackStatus struct{ relay *callbackRelay }

func (c callbackStatus) Open(ctx context.Context, options p.Value) error {
	return c.relay.call(ctx, "status", map[string]any{"method": "open", "input": options}, nil)
}
func (c callbackStatus) Frame(ctx context.Context, output string) (bool, error) {
	var raw json.RawMessage
	if err := c.relay.call(ctx, "status", map[string]any{"method": "frame", "input": output}, &raw); err != nil {
		return false, err
	}
	reply, err := p.Parse(raw)
	if err != nil {
		return false, err
	}
	more := reply.Get("continue")
	if more.Kind != p.BoolKind {
		return false, fmt.Errorf("status frame reply requires an explicit boolean continue")
	}
	return more.Bool, nil
}
func (c callbackStatus) Close(ctx context.Context) error {
	return c.relay.call(ctx, "status", map[string]any{"method": "close", "input": nil}, nil)
}

type callbackEnforcer struct{ relay *callbackRelay }

func (c callbackEnforcer) call(ctx context.Context, method string, input any) (p.Value, error) {
	var raw json.RawMessage
	err := c.relay.call(ctx, "enforcer", map[string]any{"method": method, "input": input}, &raw)
	if err != nil {
		return p.Value{}, err
	}
	return p.Parse(raw)
}
func (c callbackEnforcer) Signals(ctx context.Context, in p.Value) (p.Value, error) {
	return c.call(ctx, "signals", in)
}
func (c callbackEnforcer) Log(ctx context.Context, line string) error {
	_, err := c.call(ctx, "log", line)
	return err
}
func (c callbackEnforcer) Telemetry(ctx context.Context, event p.Value) error {
	_, err := c.call(ctx, "telemetry", event)
	return err
}
func (c callbackEnforcer) Wait(ctx context.Context, d time.Duration) error {
	_, err := c.call(ctx, "wait", map[string]any{"durationMs": d.Milliseconds()})
	return err
}

// These adapters relay only callbacks explicitly supplied by this invocation.
// No callback result becomes a process handle, Rex receipt or replay authority.
type callbackHarness struct{ relay *callbackRelay }

func (p *callbackHarness) call(ctx context.Context, method string, input any, out any) error {
	return p.relay.call(ctx, "harness", map[string]any{"method": method, "input": input}, out)
}
func (p *callbackHarness) Execute(ctx context.Context, in lifecycle.TurnInput) (lifecycle.Turn, error) {
	var v map[string]any
	if err := p.call(ctx, "execute", in, &v); err != nil {
		return lifecycle.Turn{}, err
	}
	prompt, _ := v["prompt"].(string)
	raw, _ := v["rawOutput"].(string)
	logs, _ := v["logEntries"].([]any)
	return lifecycle.Turn{Fields: v, Prompt: prompt, Raw: raw, Logs: logs}, nil
}
func (p *callbackHarness) Close() error { return p.call(context.Background(), "close", nil, nil) }
func (p *callbackHarness) Claim(ctx context.Context, session string) (func() error, error) {
	if err := p.call(ctx, "claim", map[string]any{"sessionId": session}, nil); err != nil {
		return nil, err
	}
	return func() error {
		return p.call(context.Background(), "release", map[string]any{"sessionId": session}, nil)
	}, nil
}
func (p *callbackHarness) Readiness(ctx context.Context, in lifecycle.TurnInput) ([]string, error) {
	var reasons []string
	err := p.call(ctx, "readiness", in, &reasons)
	return reasons, err
}
func (p *callbackHarness) Prepare(ctx context.Context, in lifecycle.TurnInput) error {
	return p.call(ctx, "prepare", in, nil)
}
func (p *callbackHarness) Complete(ctx context.Context, in lifecycle.TurnInput, i scheduling.Iteration) error {
	return p.call(ctx, "complete", map[string]any{"turn": in, "outcome": scheduling.Object(i)}, nil)
}
func (p *callbackHarness) Offload(ctx context.Context, in lifecycle.TurnInput, t lifecycle.Turn, i scheduling.Iteration) error {
	return p.call(ctx, "offload", map[string]any{"turn": in, "prompt": t.Prompt, "rawOutput": t.Raw, "outcome": scheduling.Object(i)}, nil)
}
func (p *callbackHarness) Checkpoint(ctx context.Context, s map[string]any, i scheduling.Iteration) (any, error) {
	var result any
	err := p.call(ctx, "checkpoint", map[string]any{"summary": s, "outcome": scheduling.Object(i)}, &result)
	return result, err
}
func (p *callbackHarness) Continuity(ctx context.Context, objective string, i scheduling.Iteration) error {
	return p.call(ctx, "continuity", map[string]any{"objective": objective, "outcome": scheduling.Object(i)}, nil)
}
func (p *callbackHarness) Hook(ctx context.Context, name string, in lifecycle.TurnInput, i *scheduling.Iteration) (string, error) {
	var result struct {
		Verdict string `json:"verdict"`
	}
	var outcome any
	if i != nil {
		outcome = scheduling.Object(*i)
	}
	err := p.call(ctx, "hook", map[string]any{"hook": name, "turn": in, "outcome": outcome}, &result)
	return result.Verdict, err
}

type callbackClock struct {
	port *callbackHarness
	now  time.Time
}

func (c *callbackClock) Now() time.Time { return c.now }
func (c *callbackClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := c.port.call(ctx, "sleep", map[string]any{"durationMs": d.Milliseconds(), "nowMs": c.now.UnixMilli()}, nil); err != nil {
		return err
	}
	c.now = c.now.Add(d)
	return nil
}
