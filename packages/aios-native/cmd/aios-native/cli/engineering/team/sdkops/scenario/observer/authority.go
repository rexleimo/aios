package observer

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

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

func (h *Host) authority(ctx context.Context, request observation) error {
	if request.Op != "workflow-bind" || (request.Kind != "before" && request.Kind != "after") {
		return errors.New("invalid authority observation stage")
	}
	owner, err := workflow.Default(h.Setup.Workspace, h.Setup.Installation)
	if err != nil {
		return err
	}
	parameters, err := p.MarshalJSONValue(map[string]any{"activationId": request.ActivationID})
	if err != nil {
		return err
	}
	stored, err := owner.StoredCapability(ctx, "read", parameters)
	if err != nil {
		return err
	}
	var value map[string]any
	if err = json.Unmarshal(stored, &value); err != nil {
		return err
	}
	command, ok := value["command"].(map[string]any)
	if !ok {
		return errors.New("independent canonical command readback unavailable")
	}
	raw, err := p.MarshalJSONValue(command)
	if err != nil {
		return err
	}
	plan, err := os.ReadFile(filepath.Join(h.Setup.Workspace, ".aios", "planning", "active.json"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	proof := map[string]any{"kind": request.Kind, "activationId": request.ActivationID, "commandSHA256": scenario.Digest(raw), "planSHA256": scenario.Digest(plan)}
	h.mu.Lock()
	defer h.mu.Unlock()
	previous := h.effects[request.ScenarioID]
	if request.Kind == "after" {
		if len(previous) != 1 || previous[0]["kind"] != "before" {
			return errors.New("original before authority readback required")
		}
		proof["unchanged"] = proof["commandSHA256"] == previous[0]["commandSHA256"] && proof["planSHA256"] == previous[0]["planSHA256"]
	}
	h.effects[request.ScenarioID] = append(previous, proof)
	return nil
}

func sourceImports(pins []scenario.SourcePin) (bool, error) {
	if len(pins) == 0 {
		return false, errors.New("actual owned source pins required for import observation")
	}
	for _, pin := range pins {
		raw, err := os.ReadFile(pin.Path)
		if err != nil {
			return false, err
		}
		if scenario.Digest(raw) != pin.SHA256 {
			return false, errors.New("owned source changed during import observation")
		}
		file, err := parser.ParseFile(token.NewFileSet(), pin.Path, raw, parser.ImportsOnly)
		if err != nil {
			return false, err
		}
		for _, item := range file.Imports {
			value, err := strconv.Unquote(item.Path.Value)
			if err != nil {
				return false, err
			}
			if strings.Contains(value, "rex-harness") {
				return false, nil
			}
		}
	}
	return true, nil
}
