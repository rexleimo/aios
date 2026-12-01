// Package collaboration composes inward Team/Harness applications with Execution.
// Execution owns parsing, clients, permissions, processes and managed publication.
package collaboration

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	harnessbindings "github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
)

// ProviderPort is supplied by the canonical Execution client registry. This
// composition never maintains a second runtime/profile catalogue.
type ProviderPort interface {
	RouteProvider(context.Context, string, string, string) (string, error)
}

type RouteConfig struct {
	Enabled bool
	Team    team.RouteConfig
	Harness harness.Application
	// DefaultHarness opens the real native host only for a Harness request.
	// Constructing Team or MCP must not open an unrelated Harness database.
	DefaultHarness *harnessbindings.Config
	Providers      ProviderPort
}

type Routes struct {
	team           *team.RouteHandler
	harness        harness.RouteHandler
	defaultHarness *harnessbindings.Config
	providers      ProviderPort
}

var _ turn.RoutePort = (*Routes)(nil)

// NewRoutePort is the outer Factory.Routes binding. A single managed turn never
// calls this port, so constructing the factory cannot open collaboration state.
// Each routed request owns and closes its actual application before returning.
func NewRoutePort(config Config) turn.RoutePort {
	config.Caller.Env = append([]string(nil), config.Caller.Env...)
	return defaultRoutePort{config: config}
}

type defaultRoutePort struct{ config Config }

func (p defaultRoutePort) Execute(ctx context.Context, input turn.TurnInput, decision turn.RouteDecision, prompt string) (result turn.RouteResult, runErr error) {
	if err := ctx.Err(); err != nil {
		return result, err
	}
	config := p.config
	if config.Workspace == "" {
		config.Workspace = input.Options.Workspace
	}
	if config.Caller.CWD == "" {
		config.Caller = input.Caller
	}
	if config.Installation == "" {
		config.Installation = config.Caller.InstallRoot
		for _, key := range []string{"AIOS_EXEC_INSTALL_ROOT", "AIOS_ROOT", "AIOS_ROOT_DIR"} {
			if config.Installation == "" {
				config.Installation = clients.Env(config.Caller.Env, key)
			}
		}
	}
	owner, err := New(config)
	if err != nil {
		return result, err
	}
	defer func() { runErr = errors.Join(runErr, owner.Close()) }()
	return owner.Routes.Execute(ctx, input, decision, prompt)
}

func NewRoutes(config RouteConfig) (*Routes, error) {
	config.Team.Enabled = config.Enabled
	teamHandler, err := team.NewRouteHandler(config.Team)
	if err != nil {
		return nil, err
	}
	if config.Enabled && config.Harness.Port == nil && config.DefaultHarness == nil {
		return nil, errors.New("enabled Harness route requires its actual application owner")
	}
	var defaults *harnessbindings.Config
	if config.DefaultHarness != nil {
		copy := *config.DefaultHarness
		copy.Caller.Env = append([]string(nil), copy.Caller.Env...)
		defaults = &copy
	}
	return &Routes{team: teamHandler, harness: harness.RouteHandler{Enabled: config.Enabled, Application: config.Harness}, defaultHarness: defaults, providers: config.Providers}, nil
}

// Bind is the outer application composition point. It changes only the supplied
// dependency value; no Execution inner package imports Team or Harness.
func Bind(dependencies execution.Dependencies, config RouteConfig) (*execution.Executor, error) {
	routes, err := NewRoutes(config)
	if err != nil {
		return nil, err
	}
	dependencies.Routes = routes
	return execution.New(dependencies)
}

func (r *Routes) Execute(ctx context.Context, input turn.TurnInput, decision turn.RouteDecision, providerPrompt string) (result turn.RouteResult, runErr error) {
	if err := ctx.Err(); err != nil {
		return turn.RouteResult{}, err
	}
	o := input.Options
	// Execution supplies its resolved Options (including Session) here. The final
	// argument is the executable Provider prompt, never a session identifier.
	session := o.Session
	mode := o.RouteExecute
	if mode == "" {
		mode = "live"
	}
	if mode != "live" && mode != "dry-run" {
		return turn.RouteResult{}, errors.New("--route-execute must be one of: dry-run, live")
	}
	switch decision.RouteMode {
	case "team", "subagent":
		workers, err := positive(o.TeamWorkers, 3)
		if err != nil {
			return turn.RouteResult{}, fmt.Errorf("--team-workers must be a positive integer: %w", err)
		}
		env := map[string]string{}
		for _, pair := range input.Caller.Env {
			if key, value, ok := strings.Cut(pair, "="); ok {
				env[key] = value
			}
		}
		request := team.RouteRequest{Mode: decision.RouteMode, ExecutionMode: mode, Options: team.Options{Task: providerPrompt, Blueprint: o.Blueprint, Session: session, Client: turn.Subagent(o.Agent, o.TeamProvider, env), Concurrency: workers, PlanPath: input.Workflow.PlanPath}}
		response, err := r.team.Handle(ctx, request)
		return adapters.MapRouteResult(response.Output, response.ProtocolOutput, response.ExitCode, response.Report, err)
	case "harness":
		iterations, err := positive(o.HarnessMaxIterations, 8)
		if err != nil {
			return turn.RouteResult{}, fmt.Errorf("--harness-max-iterations must be a positive integer: %w", err)
		}
		provider := o.HarnessProvider
		if provider == "" || provider == "auto" {
			if r.providers == nil {
				return turn.RouteResult{}, errors.New("canonical Execution route-provider resolver unavailable")
			}
			provider, err = r.providers.RouteProvider(ctx, o.Agent, provider, "harness")
			if err != nil {
				return turn.RouteResult{}, err
			}
		}
		handler := r.harness
		if handler.Enabled && handler.Application.Port == nil && r.defaultHarness != nil {
			host, err := harnessbindings.New(*r.defaultHarness)
			if err != nil {
				return turn.RouteResult{}, err
			}
			defer func() { runErr = errors.Join(runErr, host.Close()) }()
			handler.Application = host.Application()
		}
		response, err := handler.Handle(ctx, harness.Options{Session: session, Objective: providerPrompt, Provider: provider, Workspace: o.Workspace, MaxIterations: iterations, DryRun: mode == "dry-run"})
		return adapters.MapRouteResult(response.Output, response.ProtocolOutput, response.ExitCode, response.Result, err)
	default:
		return turn.RouteResult{}, fmt.Errorf("unsupported collaboration route: %s", decision.RouteMode)
	}
}

// canonicalRouteProviders uses Execution's registry and profile validation;
// collaboration does not maintain a second provider inventory.
type canonicalRouteProviders struct{}

func (canonicalRouteProviders) RouteProvider(ctx context.Context, agent, provider, _ string) (string, error) {
	if provider == "" || provider == "auto" {
		resolved, _, err := (clients.Catalogue{}).Runtime(ctx, agent)
		if err != nil {
			return "", err
		}
		provider = resolved
		if provider == "" {
			provider = "codex"
		}
	}
	_, err := adapters.HarnessProfile(ctx, provider)
	return provider, err
}

func positive(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	return turn.Positive(value)
}
