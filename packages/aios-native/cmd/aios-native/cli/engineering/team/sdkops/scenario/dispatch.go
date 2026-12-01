package scenario

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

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
	if err := text16.Unmarshal(request.Inputs, &in); err != nil {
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
