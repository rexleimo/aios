// Package bindings composes the solo application with canonical native owners.
package bindings

import (
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings/dashboard"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings/readiness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/worktree"
	team "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"io"
	"time"
)

type ReadinessPort interface {
	Profile(context.Context, string) (bool, error)
	DryRun(context.Context, harness.Options) (map[string]any, error)
	Loop(context.Context, lifecycle.TurnInput) ([]string, error)
}
type DashboardPort interface {
	Dashboard(context.Context) (map[string]any, error)
}
type PlanRuntimePort interface {
	Prepare(context.Context, lifecycle.TurnInput) error
	Complete(context.Context, lifecycle.TurnInput, scheduling.Iteration) error
}
type OffloadPort interface {
	Capture(context.Context, lifecycle.TurnInput, lifecycle.Turn, scheduling.Iteration) error
}
type Config struct {
	Workspace, Installation string
	Caller                  execution.LaunchContext
	Profiles                lifecycle.HarnessProfilePort
	Checks                  ReadinessPort
	HostProbes              readiness.HostProbe
	Turns                   lifecycle.TurnPort
	Hooks                   lifecycle.HookPort
	Clock                   lifecycle.Clock
	Dashboard               DashboardPort
	PlanRuntime             PlanRuntimePort
	Offload                 OffloadPort
	Output, Error           io.Writer
	Temp                    string
}
type Host struct {
	config      Config
	Executor    *execution.Executor
	Context     *executioncontext.Context
	Workflow    *team.Workflow
	trees       *worktree.Manager
	activeTrees map[string]worktree.View
}

func New(config Config) (*Host, error) {
	if config.Workspace == "" || config.Installation == "" {
		return nil, errors.New("harness workspace and installation roots are required")
	}
	if config.Profiles == nil {
		config.Profiles = defaultProfiles{}
	}
	executor, contextOwner, workflow, err := team.NewExecution(config.Workspace, config.Installation, config.Caller, config.Output, config.Error)
	if err != nil {
		return nil, err
	}
	if err = contextOwner.Open(); err != nil {
		return nil, err
	}
	if config.Clock == nil {
		config.Clock = lifecycle.RealClock{}
	}
	host := &Host{config: config, Executor: executor, Context: contextOwner, Workflow: workflow, trees: worktree.NewManager(worktree.NativeGit{Env: config.Caller.Env}, config.Temp), activeTrees: map[string]worktree.View{}}
	if host.config.Checks == nil {
		if config.HostProbes == nil {
			config.HostProbes = nativeHosts{probes: dashboard.NativeProbes{Process: clients.NativeProcess{}, Caller: config.Caller}}
		}
		host.config.Checks = readiness.Checks{Workspace: config.Workspace, Caller: config.Caller, Profiles: config.Profiles, Registry: clients.Catalogue{}, Data: contextOwner.Data, Hosts: config.HostProbes, Warnings: config.Error}
	}
	if host.config.PlanRuntime == nil {
		host.config.PlanRuntime = &runtimePlan{host: host, tasks: map[string]string{}}
	}
	if host.config.Hooks == nil {
		host.config.Hooks = lifecycleHooks{host: host}
	}
	return host, nil
}

// nativeHosts adapts the existing observed host-version owner to readiness's
// narrower port. It does not maintain another host registry or run model turns.
type nativeHosts struct{ probes dashboard.NativeProbes }

func (n nativeHosts) Probe(ctx context.Context, host string) (bool, bool, string, error) {
	result, err := n.probes.Probe(ctx, host)
	if err != nil {
		return false, false, "", err
	}
	registered, _ := result["registered"].(bool)
	ok, _ := result["ok"].(bool)
	detail, _ := result["detail"].(string)
	return registered, ok, detail, nil
}

type defaultProfiles struct{}

func (defaultProfiles) HarnessOptions(ctx context.Context, provider string) (execution.Options, error) {
	return adapters.HarnessProfile(ctx, provider)
}
func (h *Host) Application() harness.Application { return harness.Application{Port: h} }
func (h *Host) Close() error                     { return h.Context.Close() }
func (h *Host) requireChecks() error {
	if h.config.Checks == nil {
		return errors.New("canonical Harness readiness/registry binding unavailable")
	}
	return nil
}
func (h *Host) Dependencies(ctx context.Context, o harness.Options) (lifecycle.Dependencies, error) {
	turns := h.config.Turns
	if turns == nil {
		if h.config.Profiles == nil {
			return lifecycle.Dependencies{}, errors.New("canonical Harness profile resolver unavailable; no client catalogue fallback")
		}
		workspace := h.config.Workspace
		if tree, ok := h.activeTrees[o.Session]; ok && tree.Enabled && tree.Path != "" {
			workspace = tree.Path
		}
		runner := &capturedRun{config: h.config}
		caller := h.config.Caller
		caller.CWD = workspace
		managed := &lifecycle.ManagedTurns{Execution: runner, Transcript: runner, Profiles: h.config.Profiles, Compression: team.OuterCompression{CWD: workspace}, Caller: caller, Workspace: workspace, ContextWorkspace: h.config.Workspace, Timeout: time.Duration(o.TurnTimeoutMS) * time.Millisecond}
		turns = managed
		if o.Transport == "rpc" {
			if o.Provider != "pi" {
				return lifecycle.Dependencies{}, errors.New("--transport rpc is only supported with --provider pi")
			}
			turns = &lifecycle.PiTurns{ManagedTurns: managed, Invocation: clients.PiRPCInvocation(caller)}
		}
	}
	return lifecycle.Dependencies{Turns: turns, Context: IterationContext{Data: h.Context.Data}, Host: loopHost{host: h}, Hooks: h.config.Hooks, Clock: h.config.Clock}, nil
}
