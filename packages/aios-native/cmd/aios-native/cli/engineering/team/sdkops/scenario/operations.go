package scenario

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	clioptions "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/options"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// The original envelope includes parser and missing-task probes. Preserve the
// actual public errors as observations; never invent a preparation/readiness port.
func (b Bindings) work(ctx context.Context, request Request) (any, error) {
	var options application.Options
	if err := json.Unmarshal(request.Inputs, &options); err != nil {
		return nil, err
	}
	var probe struct {
		Unknown   []string `json:"unknownOptions"`
		BothFlags bool     `json:"teamBothModeFlags"`
	}
	if err := json.Unmarshal(request.Inputs, &probe); err != nil {
		return nil, err
	}
	if probe.BothFlags {
		return nil, errors.New("original work boundary also requires actual Harness direct-resume and ComposeTeam MCP dry-run bindings")
	}
	result, workErr := b.Application.Team.Work(ctx, options, nil)
	value := map[string]any{"exitCode": result.ExitCode, "report": result.Report}
	if workErr != nil {
		value["normalizationError"] = workErr.Error()
	}
	if len(probe.Unknown) > 0 {
		parsed, help, parseErr := clioptions.Parse("work", probe.Unknown)
		value["parserOptions"] = parsed
		value["parserHelp"] = help
		if parseErr != nil {
			value["parserError"] = parseErr.Error()
		}
	}
	return value, nil
}

func (b Bindings) command(ctx context.Context, options harness.Options, setup Setup) (result harness.Result, err error) {
	app := b.Harness
	if app.Port == nil {
		host, openErr := bindings.New(bindings.Config{Workspace: setup.Workspace, Installation: setup.Installation, Caller: execution.LaunchContext{CWD: setup.Workspace}})
		if openErr != nil {
			return result, openErr
		}
		defer func() { err = errors.Join(err, host.Close()) }()
		app = host.Application()
	}
	return app.Command(ctx, options)
}

func (b Bindings) teamOperations(ctx context.Context, fixture PreparedCase, setup Setup) (any, error) {
	if b.Direct == nil {
		return nil, errors.New("actual public Team SDK entry required")
	}
	if len(fixture.Operations) == 0 {
		return nil, errors.New("finite Team operation calls are absent")
	}
	results := []map[string]any{}
	for _, raw := range fixture.Operations {
		var request struct {
			Op string `json:"op"`
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		var output bytes.Buffer
		if request.Op == "todo-enforcer-loop" {
			value, err := runFiniteEnforcer(ctx, raw, setup.Workspace)
			if err != nil {
				return nil, err
			}
			encoded, err := p.MarshalJSONValue(value)
			if err != nil {
				return nil, err
			}
			results = append(results, map[string]any{"operation": request.Op, "value": json.RawMessage(encoded)})
			continue
		}
		if err := b.Direct(ctx, bytes.NewReader(raw), &output); err != nil {
			return nil, err
		}
		if !json.Valid(output.Bytes()) {
			return nil, errors.New("actual SDK operation result is not JSON")
		}
		results = append(results, map[string]any{"operation": request.Op, "value": json.RawMessage(output.Bytes())})
	}
	if fixture.HarnessOptions.Subcommand == "dashboard" {
		value, err := b.command(ctx, fixture.HarnessOptions, setup)
		if err != nil {
			return nil, err
		}
		results = append(results, map[string]any{"operation": "harness-dashboard", "value": value})
	}
	return map[string]any{"operations": results}, nil
}

type admissionInput struct {
	Readiness     string `json:"readiness"`
	ExecutionMode string `json:"executionMode"`
	Force         bool   `json:"force"`
	Session       string `json:"sessionId"`
}

type admissionResult struct {
	ExitCode     int    `json:"exitCode"`
	Message      string `json:"message"`
	LaunchLog    string `json:"launchLog"`
	Providers    int    `json:"providersLaunched"`
	AdmissionErr string `json:"admissionError,omitempty"`
}

type admissionHost struct {
	plan      dag.Plan
	dispatch  dag.Dispatch
	readiness map[string]any
	launchLog string
	launches  int
}

func (h *admissionHost) Prepare(_ context.Context, o application.Options) (application.Preparation, error) {
	return application.Preparation{
		Options:   o,
		Plan:      h.plan,
		Readiness: "blocked",
		Dispatch:  &h.dispatch,
		Projection: map[string]any{
			"readiness": h.readiness,
		},
	}, nil
}

func (h *admissionHost) record() error {
	h.launches++
	file, err := os.OpenFile(h.launchLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString("launch\n")
	return errors.Join(writeErr, file.Close())
}

func (h *admissionHost) Authorize(context.Context, application.Preparation) error {
	return h.record()
}

func (h *admissionHost) Finalize(context.Context, application.Preparation, []dag.Run, error) (any, error) {
	return nil, nil
}

// dispatchPlan keeps the original plan-building path for plan-shaped inputs and
// drives the canonical readiness guard for a blocked live execution request.
func (b Bindings) dispatchPlan(ctx context.Context, request Request, setup Setup) (any, error) {
	var in admissionInput
	if err := json.Unmarshal(request.Inputs, &in); err != nil {
		return nil, err
	}
	if in.Readiness == "" {
		return fixtures.BuildDispatchPlan(request.Inputs)
	}
	if in.ExecutionMode != "live" || in.Force {
		return nil, errors.New("finite admission fixture covers only live force=false requests")
	}
	phase := dag.Phase{ID: "i", Editable: true, Mode: "sequential", Prefixes: []string{"src"}}
	plan := dag.Plan{Title: "Original finite admission", Blueprint: "feature", Phases: []dag.Phase{phase}}
	dispatch, err := dag.LocalPlan(plan)
	if err != nil {
		return admissionResult{AdmissionErr: err.Error()}, nil
	}
	logPath := filepath.Join(setup.Workspace, ".aios", "synthetic-admission", "launches.log")
	host := &admissionHost{
		plan:      plan,
		dispatch:  dispatch,
		readiness: map[string]any{"verdict": "blocked", "blockedReasons": []string{"plan readiness is blocked"}, "nextActions": []string{"aios plan fix"}},
		launchLog: logPath,
	}
	app := application.Application{Host: host}
	session := strings.TrimSpace(in.Session)
	if session == "" {
		session = "synthetic-admission"
	}
	result, err := app.Orchestrate(ctx, application.Options{Task: "synthetic admission", Blueprint: "feature", Session: session, Mode: "live", Dispatch: "local", Format: "json"})
	if err != nil {
		return nil, err
	}
	message, _ := result.Report["message"].(string)
	return admissionResult{ExitCode: result.ExitCode, Message: message, LaunchLog: logPath, Providers: host.launches}, nil
}

func (b Bindings) Execute(ctx context.Context, request Request, fixture PreparedCase, setup Setup) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b.Application == nil {
		return nil, errors.New("scenario requires actual collaboration application")
	}
	switch request.Op {
	case "work":
		return b.work(ctx, request)
	case "build-dispatch-plan":
		return b.dispatchPlan(ctx, request, setup)
	case "dispatch-jobs":
		return fixtures.DispatchJobs(request.Inputs)
	case "journal":
		return b.journal(ctx, request, setup)
	case "groupchat":
		return fixtures.Groupchat(request.Inputs)
	case "snapshot-rollback":
		return fixtures.Snapshot(request.Inputs, setup.Workspace)
	case "quota":
		return fixtures.Quota(request.Inputs)
	case "cadence-backoff":
		return b.cadence(ctx, request, setup)
	case "invoke-client":
		return b.invoke(ctx, request, fixture, setup)
	case "harness-command":
		return HarnessCommand(setup.Workspace, request.Inputs)
	case "pi-rpc":
		return runPi(ctx, request, fixture, setup)
	case "reconcile":
		if b.Reconciliation == nil {
			return nil, errors.New("missing canonical OwnerReconcilePort.ReconcileOwned(context.Context,string,json.RawMessage)(json.RawMessage,error); caller leaseVerdict cannot establish ownership")
		}
		return b.Reconciliation.ReconcileOwned(ctx, setup.Workspace, request.Inputs)
	case "retry-blocked":
		return b.replay(ctx, fixture)
	case "persist-dispatch":
		return b.persist(ctx, request, fixture, setup)
	case "team-operations":
		return b.teamOperations(ctx, fixture, setup)
	case "workflow-bind":
		return b.workflow(ctx, request, fixture, setup)
	case "feature-reachability":
		if b.NativeFeatures == nil {
			return nil, errors.New("missing canonical NativeFeaturePort.QualifyNative(context.Context,string,json.RawMessage)(json.RawMessage,error); feature availability requires actual selected binary and compiled source closure")
		}
		return b.NativeFeatures.QualifyNative(ctx, setup.Workspace, request.Inputs)
	default:
		if b.Direct == nil {
			return nil, errors.New("actual public SDK entry required")
		}
		raw, err := p.MarshalJSONValue(request)
		if err != nil {
			return nil, err
		}
		var output bytes.Buffer
		if err = b.Direct(ctx, bytes.NewReader(raw), &output); err != nil {
			return nil, err
		}
		if !json.Valid(output.Bytes()) {
			return nil, fmt.Errorf("actual SDK result is not a finite JSON value for %s", request.Op)
		}
		return json.RawMessage(output.Bytes()), nil
	}
}
