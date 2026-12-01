package collaboration

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/delivery"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	harnessbindings "github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	teamadapters "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/adapters"
	entropybinding "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/adapters/entropy"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/routing"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/status"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/watchdog/probes"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/catalogue"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Config struct {
	Workspace, Installation string
	Caller                  execution.LaunchContext
	Output, Error           io.Writer
	Preparation             orchestration.PreparationPort
	Registry                learning.Registry
	OperationRegistry       views.Registry
	WatchdogObservations    func(context.Context, j.Value) (j.Value, error)
	ModelClients            routing.ClientRegistry
	Actions                 orchestration.ActionPort
	ContextDelivery         orchestration.ContextPort
	Cleanup                 state.CleanupPort
	Entropy                 orchestration.EntropyPort
	Phases                  *PhaseBindings
	Subagent, Groupchat     team.Application
	Routes                  *RouteConfig
}

// PhaseBindings supplies owner variations; client flags and process handling
// remain on Execution's Invocation API. Authority uses the exact admitted peer.
type PhaseBindings struct {
	Profiles       phase.ProfilePort
	ModelArguments phase.ModelArgumentsPort
	Materials      phase.PromptMaterials
	Routing        phase.RoutingPort
	Effects        phase.EffectPort
	Compression    turn.CompressionPort
	Snapshots      dag.SnapshotPort
	Client, Label  string
	Timeout        time.Duration
}

// Application is an owned application assembly, not a process supervisor.
// Close releases its canonical store; every Invocation still belongs to Execution.
type Application struct {
	Team      team.Application
	Groupchat team.Application
	Execution *execution.Executor
	// Routes is the real Team/Harness port consumed by the outer Execution factory.
	Routes    *Routes
	Context   *lifecycle.Context
	Workflow  *bindings.Workflow
	Host      *orchestration.Host
	Authority operations.PhaseAuthorityPort
}

func New(config Config) (*Application, error) {
	if config.Workspace == "" || config.Installation == "" {
		return nil, errors.New("collaboration workspace and installation roots are required")
	}
	if config.Registry == nil {
		config.Registry = clientCatalogue{}
	}
	if config.ModelClients == nil {
		config.ModelClients = clientCatalogue{}
	}
	if config.OperationRegistry == nil {
		config.OperationRegistry, _ = config.Registry.(views.Registry)
	}
	if config.WatchdogObservations == nil {
		config.WatchdogObservations = (probes.Native{Caller: config.Caller}).Observe
	}
	owner, err := workflow.Default(config.Workspace, config.Installation)
	if err != nil {
		return nil, err
	}
	bridge := &bindings.Workflow{Host: owner, SourceRoot: config.Installation, EvidenceRoot: config.Installation}
	dependencies, data := adapters.Dependencies(config.Workspace, config.Caller, config.Output, config.Error, bridge)
	if config.ContextDelivery == nil {
		config.ContextDelivery = teamadapters.ContextDelivery{Service: delivery.Service{Env: data.Env}}
	}
	if config.Entropy == nil {
		config.Entropy = entropybinding.Adapter{Context: data}
	}
	host, err := orchestration.New(orchestration.Config{Workflow: owner, Context: data, Preparation: config.Preparation, Registry: config.Registry, ModelClients: config.ModelClients, Actions: config.Actions, ContextDelivery: config.ContextDelivery, Cleanup: config.Cleanup, Entropy: config.Entropy, Warnings: config.Error})
	if err != nil {
		return nil, err
	}
	app := config.Subagent
	authority := teamadapters.PhaseAuthority{ResolveHost: func(ctx context.Context, root string) (*workflow.Host, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if root == config.Workspace {
			return owner, nil
		}
		return workflow.Default(root, config.Installation)
	}}
	var runner *phase.Runner
	if config.Phases == nil && app.Phases == nil {
		config.Phases = &PhaseBindings{}
	}
	if config.Phases != nil {
		ports := *config.Phases
		if err := bindModelRouting(&ports, data.Env); err != nil {
			return nil, errors.Join(err, host.Close())
		}
		if ports.Profiles == nil {
			ports.Profiles = &defaultProfiles{caller: config.Caller, installation: config.Installation, modelArguments: ports.ModelArguments}
		}
		if ports.Materials == nil {
			ports.Materials = defaultPromptMaterials{installation: config.Installation, clients: config.ModelClients}
		}
		runner = &phase.Runner{Prompts: phase.Prompts{Materials: ports.Materials}, Profiles: ports.Profiles, Routing: ports.Routing, Authority: authority, Compression: ports.Compression, Effects: ports.Effects, Root: config.Workspace, Client: ports.Client, ExecutorLabel: ports.Label, Timeout: ports.Timeout}
		config.Phases = &ports
		app.Phases, app.Snapshots = runner, ports.Snapshots
	}
	if app.Host == nil {
		app.Host = host
	}
	if app.Evidence == nil {
		app.Evidence = host
	}
	if app.Operations == nil {
		registry := config.OperationRegistry
		if registry == nil {
			registry, _ = config.Registry.(views.Registry)
		}
		operations := &views.Operations{Context: data, Registry: registry, WatchdogObservations: config.WatchdogObservations, EnforcerOutput: config.Error, WatchLoop: status.NativeLoop{Output: config.Output, Error: config.Error, Env: data.Env}}
		operations.Watchdog = operations.WatchdogState
		app.Operations = operations
	}
	groupApp := config.Groupchat
	if groupApp.Host == nil {
		groupApp.Host = host
	}
	if groupApp.Evidence == nil {
		groupApp.Evidence = host
	}
	groupPorts := PhaseBindings{Materials: defaultPromptMaterials{installation: config.Installation, clients: config.ModelClients}}
	if config.Phases != nil {
		groupPorts = *config.Phases
		if groupPorts.Profiles == nil && runner != nil {
			groupPorts.Profiles = runner.Profiles
		}
		if groupPorts.Materials == nil && runner != nil {
			if prompts, ok := runner.Prompts.(phase.Prompts); ok {
				groupPorts.Materials = prompts.Materials
			}
		}
	}
	if err := bindModelRouting(&groupPorts, data.Env); err != nil {
		return nil, errors.Join(err, host.Close())
	}
	if groupPorts.Profiles == nil {
		groupPorts.Profiles = &defaultProfiles{caller: config.Caller, installation: config.Installation, modelArguments: groupPorts.ModelArguments}
	}
	groupRuntime := &defaultGroupchat{root: config.Workspace, installation: config.Installation, Ports: groupPorts}
	if groupApp.Runtime == nil {
		groupApp.Runtime = groupRuntime
	}
	routeConfig := RouteConfig{Enabled: true, Providers: canonicalRouteProviders{}, DefaultHarness: &harnessbindings.Config{Workspace: config.Workspace, Installation: config.Installation, Caller: config.Caller, Output: config.Output, Error: config.Error}}
	if config.Routes != nil {
		routeConfig = *config.Routes
	}
	routeConfig.Team.Subagent = app
	routeConfig.Team.Groupchat = &groupApp
	routes, err := NewRoutes(routeConfig)
	if err != nil {
		return nil, errors.Join(err, host.Close())
	}
	dependencies.Routes = routes
	executor, err := execution.New(dependencies)
	if err != nil {
		return nil, errors.Join(err, host.Close())
	}
	if runner != nil {
		runner.Execution = executor
	}
	groupRuntime.Execution = executor
	return &Application{Team: app, Groupchat: groupApp, Execution: executor, Routes: routes, Context: data, Workflow: bridge, Host: host, Authority: authority}, nil
}

func (a *Application) Close() error { return a.Host.Close() }

func bindModelRouting(ports *PhaseBindings, env map[string]string) error {
	if ports.Routing != nil && ports.ModelArguments != nil {
		return nil
	}
	router, err := teamadapters.NewModelRouting(env)
	if err != nil {
		return err
	}
	if ports.Routing == nil {
		ports.Routing = router
	}
	if ports.ModelArguments == nil {
		ports.ModelArguments = router
	}
	return nil
}

// defaultPromptMaterials adapts canonical role cards and pure renderers. It never
// reads parent transcripts or invents persona content when a card is missing.
type defaultPromptMaterials struct {
	installation string
	clients      routing.ClientRegistry
}

func (m defaultPromptMaterials) AgentPrompt(ctx context.Context, agent, role string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	agent, role = strings.TrimSpace(agent), strings.TrimSpace(role)
	if agent == "" && role == "" {
		return "", nil
	}
	cards, _, err := catalogue.Load(m.installation)
	if err != nil {
		return "", err
	}
	if agent != "" {
		card := cards.Get(agent)
		if card.Nullish() {
			return "", errors.New("unknown canonical Team agent: " + agent)
		}
		return card.Get("systemPrompt").Text, nil
	}
	for _, field := range cards.Members {
		if field.Value.Get("role").Text == role {
			return field.Value.Get("systemPrompt").Text, nil
		}
	}
	return "", errors.New("unknown canonical Team role: " + role)
}

func (m defaultPromptMaterials) RoutingSection(ctx context.Context, raw []byte) (string, error) {
	return routing.PromptSection(ctx, raw, m.clients)
}

func (defaultPromptMaterials) DispatchBrief(ctx context.Context, in phase.BriefRequest) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return phase.RenderDispatchBrief(in)
}

// clientCatalogue translates canonical Execution facts to Team's consumer ports.
// Profile, launch and process authority stay with Execution.
type clientCatalogue struct{ clients.Catalogue }

func (c clientCatalogue) FromRuntime(ctx context.Context, runtime string) (string, bool, error) {
	return c.Runtime(ctx, runtime)
}

func (c clientCatalogue) Provider(ctx context.Context, provider string) (views.ProviderInfo, error) {
	view, err := c.Catalogue.Provider(ctx, provider)
	return views.ProviderInfo{Agent: view.Agent, TeamSupported: view.TeamSupported, Choices: view.Choices}, err
}

func (c clientCatalogue) Presentation(ctx context.Context, provider, command string) (routing.ClientView, error) {
	view, err := c.Catalogue.Presentation(ctx, provider, command)
	return routing.ClientView{Client: view.Client, Unattended: view.Unattended, InsertAfter: view.InsertAfter}, err
}

type defaultProfiles struct {
	caller         execution.LaunchContext
	installation   string
	modelArguments phase.ModelArgumentsPort
	mu             sync.Mutex
	resources      map[string]string
}

func (p *defaultProfiles) Invocation(ctx context.Context, client string, prepared phase.Prepared, job dag.Job) (execution.InvocationInput, error) {
	profile, err := adapters.TeamProfile(ctx, client, p.caller.Env)
	if err != nil {
		return execution.InvocationInput{}, err
	}
	// Model arguments must arrive through their structured model/client owner;
	// never parse a report's cliCommand or silently discard a requested model.
	var extra []string
	if len(job.Launch.ModelRouting) != 0 && string(job.Launch.ModelRouting) != "null" {
		if p.modelArguments == nil {
			return execution.InvocationInput{}, errors.New("canonical routed model arguments binding required for default Team profile")
		}
		extra, err = p.modelArguments.Arguments(ctx, client, job)
		if err != nil {
			return execution.InvocationInput{}, err
		}
	}
	profile.SystemText = prepared.System
	if client == "codex-cli" {
		schema := filepath.Join(p.installation, "scripts", "lib", "tooling", "specs", "registry", "agent-handoff.schema.json")
		if _, err := os.Stat(schema); err != nil {
			return execution.InvocationInput{}, err
		}
		dir, err := os.MkdirTemp("", "aios-codex-last-message-")
		if err != nil {
			return execution.InvocationInput{}, err
		}
		last := filepath.Join(dir, "handoff.json")
		profile.CodexOutput = clients.CodexOutput{SchemaPath: schema, LastMessagePath: last, Color: "never"}
		p.mu.Lock()
		if p.resources == nil {
			p.resources = map[string]string{}
		}
		p.resources[last] = dir
		p.mu.Unlock()
	}
	return execution.InvocationInput{Client: client, Prompt: prepared.User, ExtraArgs: extra, Profile: profile, Caller: p.caller}, nil
}

// ReleaseInvocation can remove only directories this profile instance created.
// Caller paths, captures and canonical Execution lifecycle remain separate.
func (p *defaultProfiles) ReleaseInvocation(in execution.InvocationInput) error {
	if in.Profile == nil || in.Profile.CodexOutput.LastMessagePath == "" {
		return nil
	}
	last := in.Profile.CodexOutput.LastMessagePath
	p.mu.Lock()
	dir, owned := p.resources[last]
	delete(p.resources, last)
	p.mu.Unlock()
	if !owned || !strings.HasPrefix(filepath.Base(dir), "aios-codex-last-message-") {
		return errors.New("unregistered Team structured-output resource")
	}
	return os.RemoveAll(dir)
}

func (*defaultProfiles) HarnessOptions(ctx context.Context, provider string) (execution.Options, error) {
	return adapters.HarnessProfile(ctx, provider)
}
