// Package scenario binds explicit finite fixture requests to existing production
// entry ports. It owns neither business policy nor independent witness facts.
package scenario

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Request struct {
	SchemaVersion int             `json:"schemaVersion"`
	Op            string          `json:"op"`
	ScenarioID    string          `json:"scenarioId"`
	SetupHandle   string          `json:"setupHandle"`
	Inputs        json.RawMessage `json:"inputs"`
	Callbacks     []string        `json:"callbacks"`
}

// PreparedCase is fixture configuration, never a verdict. Original requests and
// assertions remain separate immutable files. No expected output is accepted.
type PreparedCase struct {
	RequestPath         string                      `json:"requestPath"`
	RequestSHA256       string                      `json:"requestSHA256"`
	Invocations         []execution.InvocationInput `json:"invocations,omitempty"`
	HarnessOptions      harness.Options             `json:"harnessOptions,omitempty"`
	PiInvocation        clients.Invocation          `json:"piInvocation,omitempty"`
	PiMessages          []map[string]any            `json:"piMessages,omitempty"`
	PiPending           map[string]any              `json:"piPending,omitempty"`
	ClientEvents        string                      `json:"clientEvents,omitempty"`
	ReplayPlan          json.RawMessage             `json:"replayPlan,omitempty"`
	ReplayDocument      json.RawMessage             `json:"replayDocument,omitempty"`
	ReplayDirectory     string                      `json:"replayDirectory,omitempty"`
	ReplayRelative      string                      `json:"replayRelative,omitempty"`
	CleanupArtifact     string                      `json:"cleanupArtifact,omitempty"`
	RequireCleanup      bool                        `json:"requireCleanup,omitempty"`
	EvidenceReport      map[string]any              `json:"evidenceReport,omitempty"`
	Session             string                      `json:"session,omitempty"`
	FaultBeforeRewrite  bool                        `json:"faultBeforeRewrite,omitempty"`
	Operations          []json.RawMessage           `json:"operations,omitempty"`
	Plan                dag.Plan                    `json:"plan,omitempty"`
	Job                 dag.Job                     `json:"job,omitempty"`
	Phase               dag.Phase                   `json:"phase,omitempty"`
	RescaffoldReadonly  bool                        `json:"rescaffoldReadonly,omitempty"`
	StaleEvidence       bool                        `json:"staleEvidence,omitempty"`
	PrivateClientRoot   string                      `json:"privateClientRoot,omitempty"`
	ClientBinarySHA256  string                      `json:"clientBinarySHA256,omitempty"`
	CodexOutput         clients.CodexOutput         `json:"codexOutput,omitempty"`
	InvocationTimeoutMS int                         `json:"invocationTimeoutMs,omitempty"`
	CaptureProbe        *clients.Invocation         `json:"captureProbe,omitempty"`
}

type SourcePin struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type Setup struct {
	Kind           string                  `json:"kind"`
	Handle         string                  `json:"handle"`
	Workspace      string                  `json:"workspace"`
	Installation   string                  `json:"installation"`
	Network        bool                    `json:"network"`
	RealClients    bool                    `json:"realClients"`
	ObserverURL    string                  `json:"observerURL"`
	ObserverToken  string                  `json:"observerToken"`
	ObserverOrigin string                  `json:"observerOrigin"`
	Cases          map[string]PreparedCase `json:"cases"`
	OwnedSources   []SourcePin             `json:"ownedSources"`
}

// These missing cross-owner producer contracts intentionally have no default.
// A leaseVerdict or staleBuild flag is not a process/selector observation.
type OwnerReconcilePort interface {
	ReconcileOwned(context.Context, string, json.RawMessage) (json.RawMessage, error)
}
type NativeFeaturePort interface {
	QualifyNative(context.Context, string, json.RawMessage) (json.RawMessage, error)
}
type DirectSDK func(context.Context, io.Reader, io.Writer) error
type Bindings struct {
	Application    *collaboration.Application
	Harness        harness.Application
	Cleanup        state.CleanupPort
	Reconciliation OwnerReconcilePort
	NativeFeatures NativeFeaturePort
	Direct         DirectSDK
}

func (b Bindings) workflow(ctx context.Context, request Request, fixture PreparedCase, setup Setup) (any, error) {
	gate, err := operations.EvaluateLaunchGateWithError(ctx, setup.Workspace, fixture.Plan, fixture.Job, fixture.Phase, b.Application.Authority)
	if err != nil {
		return nil, err
	}
	if fixture.StaleEvidence {
		return b.staleEvidence(ctx, request.ScenarioID, gate, setup)
	}
	if !fixture.RescaffoldReadonly {
		return gate, nil
	}
	if b.Application.Workflow == nil || b.Application.Workflow.Host == nil {
		return nil, errors.New("canonical public Workflow plan owner unavailable")
	}
	options, err := text16.Marshal(map[string]any{"title": fixture.Plan.Title, "objective": fixture.Plan.Title, "source": "original readonly null-plan fixture"})
	if err != nil {
		return nil, err
	}
	plan, err := b.Application.Workflow.Host.Plan(ctx, workflow.PlanOperation{Kind: "start", Parameters: options})
	if err != nil {
		return nil, err
	}
	return map[string]any{"gate": gate, "plan": json.RawMessage(plan)}, nil
}

func (b Bindings) staleEvidence(ctx context.Context, scenarioID string, gate operations.LaunchGate, setup Setup) (any, error) {
	if gate.Binding == nil || gate.Binding.Activation == "" {
		return nil, errors.New("issued canonical Workflow command is required before stale-token injection")
	}
	parameters, err := text16.Marshal(map[string]any{"activationId": gate.Binding.Activation})
	if err != nil {
		return nil, err
	}
	stored, err := b.Application.Workflow.Host.StoredCapability(ctx, "read", parameters)
	if err != nil {
		return nil, err
	}
	value, err := j.Parse(stored)
	if err != nil {
		return nil, err
	}
	command := value.Get("command")
	if !command.Get("executionToken").Truthy() {
		return nil, errors.New("actual stored command has no execution token")
	}
	notify := func(kind string) error {
		return observerCall(ctx, setup, "/authority", map[string]any{"scenarioId": scenarioID, "op": "workflow-bind", "kind": kind, "activationId": gate.Binding.Activation})
	}
	if err = notify("before"); err != nil {
		return nil, err
	}
	command.Set("executionToken", j.Str(command.Get("executionToken").Text+"-unissued"))
	raw, err := command.MarshalJSON()
	if err != nil {
		return nil, err
	}
	outcome, workErr := b.Application.Workflow.Host.IngestProviderOutput(ctx, workflow.ProviderOutput{Command: raw, Output: "AIOS_REX_EVIDENCE={}", ExitCode: 0})
	if err = notify("after"); err != nil {
		return nil, errors.Join(workErr, err)
	}
	result := map[string]any{"outcome": outcome, "issuedActivation": gate.Binding.Activation}
	if workErr != nil {
		result["error"] = workErr.Error()
	}
	return result, nil
}

func (b Bindings) replay(ctx context.Context, fixture PreparedCase) (any, error) {
	if fixture.RequireCleanup {
		if err := state.GuardReplay(ctx, b.Cleanup, fixture.CleanupArtifact); err != nil {
			return map[string]any{"replayAdmitted": false, "cleanupError": err.Error()}, nil
		}
	}
	plan, err := j.Parse(fixture.ReplayPlan)
	if err != nil {
		return nil, err
	}
	replay, err := j.Parse(fixture.ReplayDocument)
	if fixture.ReplayDirectory != "" {
		replay, err = state.LoadReplayDocument(fixture.ReplayDirectory, fixture.ReplayRelative)
	}
	if err != nil {
		return nil, err
	}
	return state.ApplyReplayDocument(plan, replay)
}

type faultWriter struct {
	writes      int
	failRewrite bool
	observe     func(string, string) error
}

func (w *faultWriter) Write(file string, value any) error {
	w.writes++
	if w.failRewrite && w.writes == 2 {
		return errors.New("finite fixture fault before actual artifact rewrite")
	}
	if err := (state.FileEvidenceWriter{}).Write(file, value); err != nil {
		return err
	}
	if w.observe != nil {
		kind := "artifact"
		if w.writes > 1 {
			kind = "rewrite"
		}
		return w.observe(kind, file)
	}
	return nil
}

func (b Bindings) persist(ctx context.Context, request Request, fixture PreparedCase, setup Setup) (any, error) {
	if fixture.EvidenceReport == nil {
		return nil, errors.New("finite dispatch report fixture is absent")
	}
	if b.Application.Context == nil {
		return nil, errors.New("canonical execution ContextDB owner unavailable")
	}
	if err := b.Application.Context.Open(); err != nil {
		return nil, err
	}
	writer := &faultWriter{failRewrite: fixture.FaultBeforeRewrite}
	effect := func(kind string, fields map[string]any) error {
		fields["kind"] = kind
		fields["scenarioId"] = request.ScenarioID
		fields["op"] = request.Op
		return observerCall(ctx, setup, "/effect", fields)
	}
	writer.observe = func(kind, file string) error {
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return effect(kind, map[string]any{"file": file, "sha256": Digest(raw)})
	}
	owner := bindings.DispatchEvidence{Data: b.Application.Context.Data, Writer: writer,
		AfterEvent: func(ctx context.Context, row contextdb.Record) error {
			return effect("event", map[string]any{"row": row, "session": fixture.Session})
		},
		AfterCheckpoint: func(ctx context.Context, row contextdb.Record) error {
			return effect("checkpoint", map[string]any{"row": row, "session": fixture.Session})
		},
	}
	if err := owner.Persist(ctx, application.Options{Session: fixture.Session}, fixture.EvidenceReport); err != nil {
		return nil, err
	}
	return fixture.EvidenceReport["dispatchEvidence"], nil
}
