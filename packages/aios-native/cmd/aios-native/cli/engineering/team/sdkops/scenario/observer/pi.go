package observer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"os"
	"path/filepath"
	"time"
)

func clientEvents(file string) ([]map[string]any, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, line := range bytes.Split(raw, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row map[string]any
		if err = json.Unmarshal(line, &row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// The fixture records only bytes it actually receives. Waiting here lets the
// independent host acknowledge receipt before the candidate closes the pipe.
func (h *Host) protocolReady(parent context.Context, fixture scenario.PreparedCase) error {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		rows, err := clientEvents(fixture.ClientEvents)
		if err == nil {
			seen := map[string]bool{}
			for _, row := range rows {
				request, _ := row["request"].(map[string]any)
				method, _ := request["type"].(string)
				seen[method] = true
			}
			ready := true
			for _, message := range fixture.PiMessages {
				method, _ := message["type"].(string)
				ready = ready && seen[method]
				if method == "prompt" {
					ready = ready && seen["extension_ui_response"]
				}
			}
			if fixture.PiPending != nil {
				method, _ := fixture.PiPending["type"].(string)
				ready = ready && seen[method]
			}
			if ready {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return errors.New("actual finite RPC receipt barrier was not observed")
		case <-ticker.C:
		}
	}
}

func (h *Host) piFacts(request observation, fixture scenario.PreparedCase, raw []byte) (map[string]any, error) {
	var value struct {
		Replies      []map[string]any `json:"replies"`
		PendingError string           `json:"pendingError"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	rows, err := clientEvents(fixture.ClientEvents)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	captures := append([]map[string]any(nil), h.effects[request.ScenarioID]...)
	h.mu.Unlock()
	if len(captures) != 1 {
		return nil, errors.New("one original Pi duplex capture required")
	}
	stdout, err := os.ReadFile(filepath.Join(captures[0]["directory"].(string), "stdout"))
	if err != nil {
		return nil, err
	}
	responses := map[any]map[string]any{}
	for _, line := range bytes.Split(stdout, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var record map[string]any
		if err = json.Unmarshal(line, &record); err != nil {
			return nil, err
		}
		if record["type"] == "response" {
			responses[record["id"]] = record
		}
	}
	commands := map[any]map[string]any{}
	uiCancelled := false
	for _, row := range rows {
		record, _ := row["request"].(map[string]any)
		if record["type"] == "extension_ui_response" {
			uiCancelled = record["cancelled"] == true
		} else if record["id"] != nil {
			commands[record["id"]] = record
		}
	}
	correlated := len(value.Replies) == len(fixture.PiMessages)
	for _, reply := range value.Replies {
		response, ok := responses[reply["id"]]
		command := commands[reply["id"]]
		a, _ := p.MarshalJSONValue(response)
		b, _ := p.MarshalJSONValue(reply)
		correlated = correlated && ok && command != nil && bytes.Equal(a, b)
	}
	proof := captures[0]["termination"].(map[string]any)
	return map[string]any{"defaultUiCancelled": uiCancelled, "framingAndCorrelationPreserved": correlated, "readersJoined": proof["ReadersJoined"] == true, "canonicalCaptureReadbacks": captures, "clientEventsPath": fixture.ClientEvents, "returnedPendingError": value.PendingError, "pendingWaiterCensus": "unavailable: original transport has no independent census producer", "historicalHandleCoverage": "partial/frozen-current"}, nil
}
