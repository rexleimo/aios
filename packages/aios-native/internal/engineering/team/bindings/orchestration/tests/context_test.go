package orchestration_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type contextOwner struct {
	prepareError, beginError, finalError error
	requests                             []orchestration.ContextRequest
	mutations                            []json.RawMessage
	begins                               int
}

func (p *contextOwner) Prepare(_ context.Context, request orchestration.ContextRequest) (orchestration.ContextObservation, error) {
	p.requests = append(p.requests, request)
	if p.prepareError != nil {
		return orchestration.ContextObservation{}, p.prepareError
	}
	return orchestration.ContextObservation{Text: "PRIVATE-CONTEXT-DELIVERY", Redactions: []string{"PRIVATE-CONTEXT-DELIVERY"}, Packet: json.RawMessage(`{"plan":{"sessionId":"context-plan-session"}}`), Receipt: json.RawMessage(`{"fixture":true}`), PacketRef: "fixture:packet", ReceiptRef: "fixture:receipt", Assembly: json.RawMessage(`{"evidenceSource":"fixture-owner","evidenceTrust":"observed","budget":12000,"projectionDecisionDigest":"fixture-decision","deliveryUnits":12,"deliveryDigest":"fixture-delivery","sources":[],"contextText":"PRIVATE-CONTEXT-DELIVERY"}`), Preflight: json.RawMessage(`{"status":"observed"}`)}, nil
}
func (p *contextOwner) Begin(_ context.Context, request orchestration.ContextRequest, _ orchestration.ContextObservation) (json.RawMessage, error) {
	p.requests = append(p.requests, request)
	p.begins++
	return json.RawMessage(`{"available":true,"fixture":true}`), p.beginError
}
func (p *contextOwner) Finalize(_ context.Context, request orchestration.ContextRequest, _ orchestration.ContextObservation, mutation json.RawMessage) (json.RawMessage, error) {
	p.requests = append(p.requests, request)
	p.mutations = append(p.mutations, mutation)
	return json.RawMessage(`{"status":"observed","fixture":true}`), p.finalError
}

func TestPublicDefaultActivePlanDeliveryOrderingAndPrivateTextBoundary(t *testing.T) {
	for _, mode := range []string{"dry-run", "none", "assembly-error", "snapshot-error", "reconcile-error"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
				t.Setenv(key, root)
			}
			t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
			t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
			file := filepath.Join(root, ".aios/planning/active.json")
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			plan := `{"schemaVersion":3,"status":"active","relativePath":"docs/plans/context.md","sessionId":"context-plan-session","tasks":[{"id":"later","title":"Later task","status":"pending","dependsOn":["first"],"contextRequirements":[{"kind":"file","path":"docs/decision.md"}]},{"id":"first","title":"First task","status":"pending","targets":["scripts/one.mjs"],"type":"implementation"}]}`
			if err := os.WriteFile(file, []byte(plan), 0600); err != nil {
				t.Fatal(err)
			}
			owner := &contextOwner{}
			switch mode {
			case "assembly-error":
				owner.prepareError = errors.New("original context owner assembly error")
			case "snapshot-error":
				owner.beginError = errors.New("original context owner snapshot error")
			case "reconcile-error":
				owner.finalError = errors.New("original context owner reconciliation error")
			}
			app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: testInstallRoot(t), ContextDelivery: owner, Output: io.Discard, Error: io.Discard})
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			executionMode := "dry-run"
			if mode == "none" {
				executionMode = "none"
			}
			result, err := app.Team.Orchestrate(context.Background(), application.Options{Task: "Synthetic context delivery", Dispatch: "local", Mode: executionMode, Format: "json"})
			if err != nil {
				t.Fatal(err)
			}
			if result.ExitCode != 0 {
				t.Fatal(result)
			}
			raw, err := p.MarshalJSONValue(result.Report)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "PRIVATE-CONTEXT-DELIVERY") || result.Report["executionContext"] != nil {
				t.Fatal("runtime context leaked into report or evidence", string(raw))
			}
			if len(owner.requests) == 0 || owner.requests[0].TaskID != "later" || owner.requests[0].Mode != "observe" || !owner.requests[0].Persist {
				t.Fatal("source task selection changed", owner.requests)
			}
			if mode == "assembly-error" {
				if owner.begins != 0 || len(owner.mutations) != 0 || !strings.Contains(string(raw), owner.prepareError.Error()) {
					t.Fatal("assembly error lost or lifecycle continued", owner, string(raw))
				}
				return
			}
			if len(owner.mutations) != 1 || owner.requests[len(owner.requests)-1].Session != "context-plan-session" {
				t.Fatal("canonical reconciliation session lost", owner.requests)
			}
			if mode == "none" {
				if owner.begins != 0 || len(owner.mutations[0]) != 0 {
					t.Fatal("unexecuted plan observed mutation", owner)
				}
			} else if owner.begins != 1 {
				t.Fatal("runtime snapshot not taken once", owner.begins)
			}
			if mode == "snapshot-error" && !strings.Contains(string(owner.mutations[0]), owner.beginError.Error()) {
				t.Fatal("snapshot error disappeared", owner.mutations)
			}
			if mode == "reconcile-error" && !strings.Contains(string(raw), owner.finalError.Error()) {
				t.Fatal("reconciliation error swallowed", string(raw))
			}
			if !strings.Contains(string(raw), "execution-context-delivery") {
				t.Fatal("context not declared in phase inputs")
			}
		})
	}
}
