package adapters

import (
	"context"
	"errors"
	"fmt"
	judgmentconfig "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment"
	judgmentapp "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment/application"
	judgmentbinding "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment/surfaces/execution"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
)

// Factory supplies optional HTTP transport to the same canonical judgment owner.
// Empty Factory is the production default; it introduces no second gate/session.
type Factory struct {
	JudgmentHTTPClient *http.Client
	// Routes is supplied by the canonical Team/Harness composition owner.
	// Nil preserves an explicit error for an attempted non-single route.
	Routes turn.RoutePort
}

type Config struct {
	Workspace     string
	Caller        turn.LaunchContext
	Output, Error io.Writer
	Workflow      turn.WorkflowPort
}

// Open constructs the production bindings without mkdir, launch or store open.
// The same Port is consumed by CLI, Team and Learning. Close joins its store.
func (f Factory) Open(config Config) (execution.Port, error) {
	deps, owner := f.Dependencies(config.Workspace, config.Caller, config.Output, config.Error, config.Workflow)
	app, err := execution.New(deps)
	if err != nil {
		return nil, errors.Join(err, owner.Close())
	}
	return app, nil
}

func Dependencies(workspace string, caller turn.LaunchContext, output, stderr io.Writer, workflow turn.WorkflowPort) (execution.Dependencies, *lifecycle.Context) {
	return (Factory{}).Dependencies(workspace, caller, output, stderr, workflow)
}

// Dependencies binds concrete canonical owners without starting stores or processes.
// Workflow/learning callers supply their typed public contracts, never arbitrary JS.
func (f Factory) Dependencies(workspace string, caller turn.LaunchContext, output, stderr io.Writer, workflow turn.WorkflowPort) (execution.Dependencies, *lifecycle.Context) {
	env := map[string]string{}
	values := caller.Env
	if values == nil {
		values = os.Environ()
	}
	for _, pair := range values {
		if key, value, ok := strings.Cut(pair, "="); ok {
			env[key] = value
		}
	}
	contextOwner := &lifecycle.Context{Workspace: workspace, CallerCWD: caller.CWD, Env: env}
	if workflow == nil {
		installation := caller.InstallRoot
		if installation == "" {
			installation = env["AIOS_EXEC_INSTALL_ROOT"]
		}
		if installation == "" {
			installation = env["AIOS_ROOT"]
		}
		if installation == "" {
			installation = env["AIOS_ROOT_DIR"]
		}
		workflow = NativeWorkflow{Workspace: workspace, Installation: installation}
	}
	deps := execution.Dependencies{Context: contextOwner, Workflow: workflow, Memo: Memo{Workspace: workspace, CallerCWD: caller.CWD, Env: env}, Tooling: lifecycle.Tooling{Env: env}, Compression: Compression{}, Process: clients.NativeProcess{}, Judgment: judgmentbinding.New(judgmentapp.Options{Configuration: judgmentconfig.Options{CWD: caller.CWD, Env: env, HomeDir: env["HOME"]}, HTTPClient: f.JudgmentHTTPClient}), Sinks: turn.Sinks{Output: output, Error: stderr}}
	deps.Routes = f.Routes
	return deps, contextOwner
}

// TeamProfile preserves the existing explicit Team strategy and permission
// asymmetries. It does not choose a provider, model, prompt or retry policy.
func TeamProfile(ctx context.Context, client string, env []string) (*clients.Profile, error) {
	provider, _, err := (clients.Catalogue{}).Runtime(ctx, client)
	if err != nil {
		return nil, err
	}
	if provider == "" {
		return nil, fmt.Errorf("unknown canonical Team runtime: %s", client)
	}
	view, err := (clients.Catalogue{}).Presentation(ctx, provider, provider)
	if err != nil {
		return nil, err
	}
	profile := &clients.Profile{Mode: "team-one-shot", UnattendedArgs: append([]string{}, view.Unattended...)}
	if !turn.Bool(clients.Env(env, "AIOS_SUBAGENT_"+strings.ToUpper(provider)+"_UNATTENDED"), true) {
		profile.UnattendedArgs = []string{}
	}
	if provider == "codex" && turn.Bool(clients.Env(env, "AIOS_SUBAGENT_CODEX_DISABLE_MCP"), true) {
		profile.ConfigArgs = []string{"-c", "mcp_servers={}", "-c", "features.rmcp_client=false"}
	}
	return profile, nil
}

// HarnessProfile retains the broader runtime inventory and Codex-only source
// extra arguments. Unsupported nested one-shot handlers remain unsupported.
func HarnessProfile(ctx context.Context, provider string) (execution.Options, error) {
	requested := provider
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		provider = "codex"
	}
	for _, runtime := range turn.RuntimeIDs {
		name, _, err := (clients.Catalogue{}).Runtime(ctx, runtime)
		if err != nil {
			return execution.Options{}, err
		}
		if name != provider {
			continue
		}
		opts := turn.Defaults()
		opts.Agent = runtime
		if name == "codex" {
			view, err := (clients.Catalogue{}).Presentation(ctx, name, name)
			if err != nil {
				return opts, err
			}
			opts.ExtraArgs = append([]string{}, view.Unattended...)
		}
		return opts, nil
	}
	return execution.Options{}, fmt.Errorf("Unknown solo harness provider: %s", requested)
}
