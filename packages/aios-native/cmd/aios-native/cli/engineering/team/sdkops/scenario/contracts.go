// Package scenario binds explicit finite fixture requests to existing production
// entry ports. It owns neither business policy nor independent witness facts.
package scenario

import (
	"context"
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"io"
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
