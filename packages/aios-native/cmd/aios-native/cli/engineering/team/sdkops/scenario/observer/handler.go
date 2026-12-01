// Package observer independently reads operation artifacts. Process/storage
// claims require their canonical observation producers and cannot be supplied
// as derived booleans by the SDK candidate.
package observer

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario/observer/facts"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Host struct {
	Setup   scenario.Setup
	Stop    func()
	mu      sync.Mutex
	effects map[string][]map[string]any
}

func New(setup scenario.Setup) *Host {
	return &Host{Setup: setup, effects: map[string][]map[string]any{}}
}

type observation struct {
	ScenarioID   string         `json:"scenarioId"`
	Op           string         `json:"op"`
	Directory    string         `json:"directory"`
	ValueSHA256  string         `json:"valueSHA256"`
	Kind         string         `json:"kind"`
	File         string         `json:"file"`
	SHA256       string         `json:"sha256"`
	Session      string         `json:"session"`
	Row          map[string]any `json:"row"`
	ActivationID string         `json:"activationId"`
	Nonce        string         `json:"nonce"`
	Command      string         `json:"command"`
	Args         []string       `json:"args"`
}

func supported(op string) bool {
	switch op {
	case "file-policy", "normalize-work-options", "normalize-iteration", "normalize-handoff", "extract-handoff", "normalize-groupchat-config", "groupchat-rounds", "parse-harness-output", "retry-blocked", "persist-dispatch", "workflow-bind", "team-operations", "invoke-client", "pi-rpc", "normalize-outcome", "work", "build-dispatch-plan", "dispatch-jobs", "journal", "groupchat", "snapshot-rollback", "harness-command", "quota", "cadence-backoff":
		return true
	}
	return false
}

func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+h.Setup.ObserverToken {
		http.Error(w, "observer authorization required", http.StatusUnauthorized)
		return
	}
	if r.URL.Path == "/shutdown" && h.Stop != nil {
		w.WriteHeader(http.StatusNoContent)
		go h.Stop()
		return
	}
	var request observation
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	fixture, ok := h.Setup.Cases[request.ScenarioID]
	if !ok || filepath.Base(request.ScenarioID) != request.ScenarioID {
		http.Error(w, "original scenario unavailable", 400)
		return
	}
	original, err := os.ReadFile(fixture.RequestPath)
	if err != nil || scenario.Digest(original) != fixture.RequestSHA256 {
		http.Error(w, "immutable request hash mismatch", 409)
		return
	}
	var originalRequest scenario.Request
	if err = text16.Unmarshal(original, &originalRequest); err != nil || originalRequest.Op != request.Op || originalRequest.ScenarioID != request.ScenarioID {
		http.Error(w, "original operation identity mismatch", 409)
		return
	}
	if !supported(request.Op) {
		http.Error(w, "independent live process/owner/selector or storage observation producer required for "+request.Op, http.StatusPreconditionFailed)
		return
	}
	if r.URL.Path == "/prepare" {
		if err := h.prepare(r.Context(), request, fixture); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/effect" {
		if err := h.effect(r.Context(), request, fixture); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/authority" {
		if err := h.authority(r.Context(), request); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path != "/observe" {
		if r.URL.Path == "/protocol" {
			if err := h.protocolReady(r.Context(), fixture); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path == "/capture" {
			if err := h.capture(request, fixture); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
		return
	}
	if err = h.observe(request, fixture); err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Host) observe(request observation, fixture scenario.PreparedCase) error {
	rawRoot := filepath.Join(h.Setup.Workspace, "raw")
	relative, err := filepath.Rel(rawRoot, request.Directory)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return errors.New("observation directory escapes owned raw root")
	}
	input, err := os.ReadFile(filepath.Join(request.Directory, "request.raw"))
	if err != nil {
		return err
	}
	if scenario.Digest(input) != fixture.RequestSHA256 {
		return errors.New("actual operation input differs from original")
	}
	valueFile := filepath.Join(request.Directory, "value.json")
	raw, err := os.ReadFile(valueFile)
	if err != nil {
		return err
	}
	if scenario.Digest(raw) != request.ValueSHA256 || !json.Valid(raw) {
		return errors.New("actual operation output hash or JSON mismatch")
	}
	observed := map[string]any{}
	if request.Op == "quota" || request.Op == "cadence-backoff" {
		fields, readErr := facts.Pacing(request.Op, raw, h.Setup.Workspace)
		if readErr != nil {
			return readErr
		}
		for key, value := range fields {
			observed[key] = value
		}
	}
	if request.Op == "dispatch-jobs" {
		fields, readErr := facts.Dispatch(request.Op, raw)
		if readErr != nil {
			return readErr
		}
		for key, value := range fields {
			observed[key] = value
		}
	}
	if request.Op == "journal" {
		h.mu.Lock()
		effects := append([]map[string]any(nil), h.effects[request.ScenarioID]...)
		h.mu.Unlock()
		if len(effects) > 0 {
			order := make([]string, 0, len(effects))
			seen := map[string]bool{}
			for _, effect := range effects {
				kind, _ := effect["kind"].(string)
				order = append(order, kind)
				seen[kind] = true
				if file, ok := effect["file"].(string); ok {
					raw, readErr := os.ReadFile(file)
					if readErr != nil {
						return readErr
					}
					effect["sha256"] = scenario.Digest(raw)
				}
			}
			observed["writeOrder"] = order
			observed["ledgerAheadOfSummary"] = seen["iteration"] && !seen["summary"]
			observed["iterationFileRetained"] = seen["iteration"]
			observed["summaryRepaired"] = seen["summary"]
			observed["orderedStageFiles"] = effects
		}
		fields, readErr := facts.Journal(request.Op, raw, h.Setup.Workspace)
		if readErr != nil {
			return readErr
		}
		for key, value := range fields {
			observed[key] = value
		}
	}
	if request.Op == "groupchat" {
		var original scenario.Request
		if err = text16.Unmarshal(input, &original); err != nil {
			return err
		}
		fields, readErr := facts.Groupchat(request.Op, original.Inputs, raw)
		if readErr != nil {
			return readErr
		}
		for key, value := range fields {
			observed[key] = value
		}
	}
	if request.Op == "snapshot-rollback" {
		var original scenario.Request
		if err = text16.Unmarshal(input, &original); err != nil {
			return err
		}
		fields, readErr := facts.Snapshot(request.Op, original.Inputs, raw, h.Setup.Workspace)
		if readErr != nil {
			return readErr
		}
		for key, value := range fields {
			observed[key] = value
		}
	}
	if request.Op == "harness-command" {
		fields, readErr := facts.Harness(request.Op, raw)
		if readErr != nil {
			return readErr
		}
		for key, value := range fields {
			observed[key] = value
		}
	}
	if request.Op == "work" || request.Op == "build-dispatch-plan" {
		var original scenario.Request
		if err = text16.Unmarshal(input, &original); err != nil {
			return err
		}
		fields, readErr := facts.Planning(request.Op, original.Inputs, raw, h.Setup.Workspace)
		if readErr != nil {
			return readErr
		}
		for key, value := range fields {
			observed[key] = value
		}
	}
	if request.Op == "pi-rpc" {
		facts, readErr := h.piFacts(request, fixture, raw)
		if readErr != nil {
			return readErr
		}
		for key, value := range facts {
			observed[key] = value
		}
	}
	if request.Op == "invoke-client" {
		facts, readErr := h.invocationFacts(request, fixture, raw)
		if readErr != nil {
			return readErr
		}
		for key, value := range facts {
			observed[key] = value
		}
	}
	if request.Op == "workflow-bind" {
		var value map[string]any
		if err = text16.Unmarshal(raw, &value); err != nil {
			return err
		}
		if binding, ok := value["rexBinding"].(map[string]any); ok {
			observed["workItemKey"] = binding["workItemKey"]
		}
		if fixture.RescaffoldReadonly {
			gate, _ := value["gate"].(map[string]any)
			rawPlan, readErr := os.ReadFile(filepath.Join(h.Setup.Workspace, ".aios", "planning", "active.json"))
			if readErr != nil {
				return readErr
			}
			var plan map[string]any
			if err = text16.Unmarshal(rawPlan, &plan); err != nil {
				return err
			}
			tasks, _ := plan["tasks"].([]any)
			observed["sourceConditionalBindingPreserved"] = gate["ok"] == true && gate["rexBinding"] == nil && len(tasks) > 0
			observed["rescaffoldPlanSHA256"] = scenario.Digest(rawPlan)
		}
		if fixture.StaleEvidence {
			h.mu.Lock()
			effects := append([]map[string]any(nil), h.effects[request.ScenarioID]...)
			h.mu.Unlock()
			if len(effects) != 2 {
				return errors.New("independent before/after authority readbacks required")
			}
			observed["evidenceAccepted"] = effects[1]["unchanged"] != true
			clean, readErr := sourceImports(h.Setup.OwnedSources)
			if readErr != nil {
				return readErr
			}
			observed["privateRexImport"] = !clean
			observed["authorityReadbacks"] = effects
		}
	}
	if request.Op == "team-operations" {
		var value map[string]any
		if err = text16.Unmarshal(raw, &value); err != nil {
			return err
		}
		calls, _ := value["operations"].([]any)
		seen := map[string]bool{}
		for _, call := range calls {
			record, _ := call.(map[string]any)
			name, _ := record["operation"].(string)
			if record["value"] != nil {
				seen[name] = true
			}
		}
		complete := true
		for _, name := range []string{"team-status", "team-history", "team-watchdog", "skill-candidates-list", "skill-candidates-export", "harness-dashboard"} {
			complete = complete && seen[name]
		}
		observed["allPublicOperationsReachable"] = complete
		validStatusCalls := len(calls) == 2
		for _, call := range calls {
			record, _ := call.(map[string]any)
			value, _ := record["value"].(map[string]any)
			_, hasCode := value["exitCode"]
			validStatusCalls = validStatusCalls && record["operation"] == "team-status" && hasCode
		}
		observed["sourceInteractionRulesPreserved"] = validStatusCalls
		modelLaunches := 0
		entries, readErr := os.ReadDir(filepath.Join(h.Setup.Workspace, ".aios", "synthetic-enforcer"))
		if readErr == nil {
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), "launch-") {
					modelLaunches++
				}
			}
		} else if !os.IsNotExist(readErr) {
			return readErr
		}
		observed["modelLaunches"] = modelLaunches
		for _, call := range calls {
			record, _ := call.(map[string]any)
			if record["operation"] != "todo-enforcer-loop" {
				continue
			}
			enforcer, _ := record["value"].(map[string]any)
			if code, ok := enforcer["exitCode"].(float64); ok {
				observed["enforcerExitCode"] = int(code)
			}
		}
	}
	if request.Op == "retry-blocked" {
		var result map[string]any
		if err = text16.Unmarshal(raw, &result); err != nil {
			return err
		}
		if view, ok := result["replay"].(map[string]any); ok {
			observed["replayJobs"] = view["replayJobIds"]
			observed["seedJobs"] = view["seedJobIds"]
			observed["currentIntersectionOnly"] = replayWithinCurrent(view, fixture)
		}
		if admitted, ok := result["replayAdmitted"]; ok {
			observed["replayAdmitted"] = admitted
		}
	}
	if request.Op == "persist-dispatch" {
		h.mu.Lock()
		effects := append([]map[string]any(nil), h.effects[request.ScenarioID]...)
		h.mu.Unlock()
		order := []string{}
		for _, effect := range effects {
			order = append(order, effect["kind"].(string))
		}
		observed["order"] = order
		observed["committedReadbacks"] = effects
		observed["earlierEffectsRetained"] = len(order) == 3 && order[0] == "artifact" && order[1] == "event" && order[2] == "checkpoint"
	}
	witness := map[string]any{"schemaVersion": 1, "scenarioId": request.ScenarioID, "origin": h.Setup.ObserverOrigin, "observed": observed, "observerPid": os.Getpid(), "requestSHA256": fixture.RequestSHA256, "valueSHA256": request.ValueSHA256, "valuePath": valueFile, "scope": "independent public-value/input and committed storage/authority readbacks; no original process-handle custody, native-selector admission or full-case qualification"}
	encoded, err := text16.MarshalIndent(witness, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Join(h.Setup.Workspace, "observers")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, request.ScenarioID+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("fresh independent witness required: %w", err)
	}
	_, writeErr := file.Write(encoded)
	return errors.Join(writeErr, file.Close())
}
