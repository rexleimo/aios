package harness

import (
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"strings"
)

type Options struct {
	Subcommand, Session, Objective, Provider, Profile, Transport, Workspace, Reason, BaseRef string
	MaxIterations                                                                            int
	DryRun, JSON, Worktree                                                                   bool
	Pacing                                                                                   *lifecycle.Pacing
	TurnTimeoutMS                                                                            int64
	Hooks                                                                                    *bool
}
type CommandPort interface {
	EnsureSession(context.Context, Options) (string, string, error)
	Store(string) journal.Store
	DryRun(context.Context, Options, map[string]any) (map[string]any, error)
	Readiness(context.Context, Options) (bool, error)
	Worktree(context.Context, Options, map[string]any) (map[string]any, error)
	FinalizeWorktree(context.Context, Options, map[string]any, string) (map[string]any, error)
	Dependencies(context.Context, Options) (lifecycle.Dependencies, error)
	Dashboard(context.Context) (map[string]any, error)
}
type Application struct{ Port CommandPort }
type Result struct {
	ExitCode int            `json:"exitCode"`
	Status   map[string]any `json:"status,omitempty"`
	Result   map[string]any `json:"result,omitempty"`
}

func (a Application) Command(ctx context.Context, o Options) (Result, error) {
	if a.Port == nil {
		return Result{}, errors.New("canonical harness command host unavailable")
	}
	if o.Subcommand == "" {
		o.Subcommand = "run"
	}
	if o.Provider == "" {
		o.Provider = "codex"
	}
	if o.Profile == "" {
		o.Profile = "standard"
	}
	if o.Subcommand == "dashboard" {
		data, err := a.Port.Dashboard(ctx)
		return Result{Result: data}, err
	}
	if o.Subcommand == "run" {
		if o.Transport == "rpc" && o.Provider != "pi" {
			return Result{}, errors.New("--transport rpc is only supported with --provider pi")
		}
		o.Objective = strings.TrimSpace(o.Objective)
		if o.Objective == "" {
			return Result{}, errors.New("harness run requires --objective")
		}
		session, client, err := a.Port.EnsureSession(ctx, o)
		if err != nil {
			return Result{}, err
		}
		o.Session = session
		store := a.Port.Store(o.Session)
		if store.WorkspaceRoot == "" {
			store.WorkspaceRoot = o.Workspace
		}
		_, err = store.Init(map[string]any{"objective": o.Objective, "provider": o.Provider, "clientId": client, "profile": o.Profile, "workspaceRoot": o.Workspace, "worktree": map[string]any{"enabled": o.Worktree, "baseRef": o.BaseRef}})
		if err != nil {
			return Result{}, err
		}
	}
	store := a.Port.Store(o.Session)
	summary, err := store.Summary()
	if err != nil {
		return Result{}, err
	}
	if summary == nil {
		return Result{ExitCode: 1}, nil
	}
	switch o.Subcommand {
	case "status":
		status, err := Status(store, summary)
		return Result{Status: status}, err
	case "stop":
		reason := strings.TrimSpace(o.Reason)
		if reason == "" {
			reason = "operator-request"
		}
		if _, err = store.Control(true, reason); err != nil {
			return Result{}, err
		}
		summary["stopRequested"] = true
		if summary, err = store.WriteSummary(summary); err != nil {
			return Result{}, err
		}
		status, err := Status(store, summary)
		return Result{Status: status}, err
	case "run", "resume":
		// Direct resume dry-run is strictly before clear-stop/worktree mutation.
		if o.DryRun {
			report, err := a.Port.DryRun(ctx, o, summary)
			code := 0
			if report["verdict"] == "blocked" {
				code = 1
			}
			return Result{ExitCode: code, Result: report}, err
		}
		if o.Subcommand == "run" {
			ready, err := a.Port.Readiness(ctx, o)
			if err != nil {
				return Result{}, err
			}
			if !ready {
				return Result{ExitCode: 1}, nil
			}
		} else {
			if _, err = store.Control(false, ""); err != nil {
				return Result{}, err
			}
			summary["stopRequested"] = false
		}
		tree, err := a.Port.Worktree(ctx, o, summary)
		if err != nil {
			return Result{}, err
		}
		if tree != nil {
			summary["worktree"] = tree
		}
		if summary, err = store.WriteSummary(summary); err != nil {
			return Result{}, err
		}
		provider := scheduling.Text(summary["provider"])
		o.Provider = provider
		if o.Transport == "rpc" && provider != "pi" {
			return Result{}, errors.New("--transport rpc is only supported with --provider pi")
		}
		deps, err := a.Port.Dependencies(ctx, o)
		if err != nil {
			return Result{}, err
		}
		deps.Store = store
		if o.Hooks != nil && !*o.Hooks {
			deps.Hooks = nil
		}
		loop, err := lifecycle.Run(ctx, lifecycle.Options{Resume: o.Subcommand == "resume", Session: o.Session, Objective: scheduling.Text(summary["objective"]), Provider: provider, Client: scheduling.Text(summary["clientId"]), Profile: scheduling.Text(summary["profile"]), MaxIterations: o.MaxIterations, Pacing: o.Pacing}, deps)
		if err != nil {
			if o.Subcommand == "run" {
				_, cleanupErr := a.Port.FinalizeWorktree(ctx, o, tree, "failed")
				if cleanupErr != nil {
					return Result{}, errors.Join(err, cleanupErr)
				}
			}
			return Result{}, err
		}
		final, err := a.Port.FinalizeWorktree(ctx, o, tree, scheduling.Text(loop.Summary["status"]))
		if err != nil {
			return Result{}, err
		}
		if final != nil {
			loop.Summary["worktree"] = final
			loop.Summary, err = store.WriteSummary(loop.Summary)
			if err != nil {
				return Result{}, err
			}
		}
		status, err := Status(store, loop.Summary)
		return Result{Status: status}, err
	}
	return Result{ExitCode: 1}, nil
}
func Status(store journal.Store, summary map[string]any) (map[string]any, error) {
	return store.Status(summary)
}

// RouteHandler is the inward Harness business entry. Execution's route consumer
// belongs at the outer composition root; this handler starts no extra supervisor.
type RouteHandler struct {
	Enabled     bool
	Application Application
}
type RouteResponse struct {
	ExitCode               int
	Output, ProtocolOutput string
	Result                 Result
}

func (h RouteHandler) Handle(ctx context.Context, options Options) (RouteResponse, error) {
	if err := ctx.Err(); err != nil {
		return RouteResponse{}, err
	}
	if !h.Enabled {
		return RouteResponse{}, errors.New("Harness routed application is disabled")
	}
	options.Subcommand = "run"
	options.Profile = "standard"
	options.Worktree = true
	options.BaseRef = "HEAD"
	hooks := true
	options.Hooks = &hooks
	options.JSON = true
	result, err := h.Application.Command(ctx, options)
	if err != nil {
		return RouteResponse{}, err
	}
	value := result.Status
	if result.Result != nil {
		value = result.Result
	}
	encoded, err := p.MarshalIndentJSONValue(value, "", "  ")
	if err != nil {
		return RouteResponse{}, err
	}
	return RouteResponse{ExitCode: result.ExitCode, Output: string(encoded), ProtocolOutput: string(encoded), Result: result}, nil
}
