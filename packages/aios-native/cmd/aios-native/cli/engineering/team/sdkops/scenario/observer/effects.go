package observer

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

func (h *Host) effect(ctx context.Context, request observation, fixture scenario.PreparedCase) error {
	if request.Op == "journal" {
		return h.journalEffect(request)
	}
	if request.Op != "persist-dispatch" {
		return errors.New("write readback is only bound to canonical dispatch persistence")
	}
	proof := map[string]any{"kind": request.Kind}
	switch request.Kind {
	case "artifact", "rewrite":
		rel, err := filepath.Rel(h.Setup.Workspace, request.File)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return errors.New("artifact escapes owned workspace")
		}
		raw, err := os.ReadFile(request.File)
		if err != nil {
			return err
		}
		if scenario.Digest(raw) != request.SHA256 {
			return errors.New("actual artifact readback hash differs")
		}
		var document map[string]any
		if err = json.Unmarshal(raw, &document); err != nil {
			return err
		}
		_, rewritten := document["dispatchEvidence"]
		if rewritten != (request.Kind == "rewrite") {
			return errors.New("actual artifact stage differs from observation notification")
		}
		proof["file"] = request.File
		proof["sha256"] = request.SHA256
	case "event", "checkpoint":
		if request.Session != fixture.Session {
			return errors.New("canonical session readback identity differs")
		}
		owner, err := h.data()
		if err != nil {
			return err
		}
		defer owner.Close()
		rows, err := owner.Data.ReadSessionEvents(ctx, request.Session)
		if request.Kind == "checkpoint" {
			rows, err = owner.Data.ReadSessionCheckpoints(ctx, request.Session)
		}
		if err != nil {
			return err
		}
		found := false
		want, err := p.MarshalJSONValue(request.Row)
		if err != nil {
			return err
		}
		for _, row := range rows {
			actual, err := p.MarshalJSONValue(row)
			if err != nil {
				return err
			}
			var left, right any
			if err = json.Unmarshal(actual, &left); err != nil {
				return err
			}
			if err = json.Unmarshal(want, &right); err != nil {
				return err
			}
			if reflect.DeepEqual(left, right) {
				found = true
				break
			}
		}
		if !found {
			return errors.New("notified canonical row absent from independently read actual session records")
		}
		proof["session"] = request.Session
		proof["row"] = request.Row
	default:
		return errors.New("unknown committed evidence stage")
	}
	h.mu.Lock()
	h.effects[request.ScenarioID] = append(h.effects[request.ScenarioID], proof)
	h.mu.Unlock()
	return nil
}

func (h *Host) journalEffect(request observation) error {
	allowed := map[string]bool{"checkpoint": true, "iteration": true, "log": true, "continuity": true, "summary": true}
	if !allowed[request.Kind] {
		return errors.New("unknown ordered journal stage")
	}
	proof := map[string]any{"kind": request.Kind}
	if request.File != "" {
		rel, err := filepath.Rel(h.Setup.Workspace, request.File)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return errors.New("journal stage file escapes owned workspace")
		}
		proof["file"] = request.File
	} else if request.Kind != "checkpoint" {
		return errors.New("journal stage requires its committed file")
	}
	h.mu.Lock()
	h.effects[request.ScenarioID] = append(h.effects[request.ScenarioID], proof)
	h.mu.Unlock()
	return nil
}

func replayWithinCurrent(view map[string]any, fixture scenario.PreparedCase) bool {
	var plan map[string]any
	if json.Unmarshal(fixture.ReplayPlan, &plan) != nil {
		return false
	}
	current := map[string]bool{}
	jobs, _ := plan["jobs"].([]any)
	for _, value := range jobs {
		job, _ := value.(map[string]any)
		id, _ := job["jobId"].(string)
		current[id] = true
	}
	ids, _ := view["replayJobIds"].([]any)
	if len(ids) == 0 {
		return false
	}
	for _, value := range ids {
		id, _ := value.(string)
		if !current[id] {
			return false
		}
	}
	return true
}
