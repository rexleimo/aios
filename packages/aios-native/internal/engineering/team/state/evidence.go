package state

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"os"
	"path/filepath"
)

type Evidence struct {
	Persisted    bool   `json:"persisted"`
	Reason       string `json:"reason,omitempty"`
	Mode         string `json:"mode,omitempty"`
	Artifact     string `json:"artifactPath,omitempty"`
	Kind         string `json:"eventKind,omitempty"`
	EventID      string `json:"eventId,omitempty"`
	CheckpointID string `json:"checkpointId,omitempty"`
	Status       string `json:"checkpointStatus,omitempty"`
	Error        string `json:"error,omitempty"`
}
type EvidenceContext interface {
	Event(context.Context, map[string]any) (int, error)
	Checkpoint(context.Context, map[string]any) (int, error)
}
type EvidenceWriter interface{ Write(string, any) error }
type FileEvidenceWriter struct{}

func (FileEvidenceWriter) Write(file string, value any) error {
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	raw, err := p.MarshalIndentJSONValue(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(raw, '\n'), 0644)
}

type EvidenceInput struct {
	Session, Mode, Artifact, AbsoluteArtifact, Stamp string
	Payload                                          map[string]any
	Event, Checkpoint                                map[string]any
	EventAfterWrite                                  func() (map[string]any, error)
	CheckpointForEvent                               func(int) map[string]any
	JobCount                                         int
	OK                                               bool
}

func PersistEvidence(ctx context.Context, in EvidenceInput, port EvidenceContext, writer EvidenceWriter) (Evidence, error) {
	if in.Mode == "" {
		return Evidence{Reason: "dispatch-run-missing"}, nil
	}
	if in.Mode != "dry-run" && in.Mode != "live" || in.Mode == "live" && in.JobCount == 0 {
		return Evidence{Reason: "mode-unsupported", Mode: in.Mode}, nil
	}
	if in.Session == "" {
		return Evidence{Reason: "session-required", Mode: "contextdb"}, nil
	}
	if writer == nil {
		writer = FileEvidenceWriter{}
	}
	if err := writer.Write(in.AbsoluteArtifact, in.Payload); err != nil {
		return Evidence{}, err
	}
	result := Evidence{Mode: "contextdb", Artifact: in.Artifact, Kind: "orchestration.dispatch-run"}
	fail := func(err error) (Evidence, error) {
		return Evidence{Mode: "contextdb", Artifact: in.Artifact, Kind: "orchestration.dispatch-run", Error: err.Error()}, nil
	}
	if port == nil {
		return fail(fmt.Errorf("canonical ContextDB evidence port unavailable"))
	}
	eventInput := in.Event
	if in.EventAfterWrite != nil {
		var err error
		eventInput, err = in.EventAfterWrite()
		if err != nil {
			return fail(err)
		}
	}
	event, err := port.Event(ctx, eventInput)
	if err != nil {
		return fail(err)
	}
	checkpointInput := in.Checkpoint
	if in.CheckpointForEvent != nil {
		checkpointInput = in.CheckpointForEvent(event)
	}
	checkpoint, err := port.Checkpoint(ctx, checkpointInput)
	if err != nil {
		return fail(err)
	}
	result.Persisted = true
	result.EventID = fmt.Sprintf("%s#%d", in.Session, event)
	result.CheckpointID = fmt.Sprintf("%s#C%d", in.Session, checkpoint)
	result.Status = "blocked"
	if in.OK {
		result.Status = "running"
	}
	payload := map[string]any{}
	for k, v := range in.Payload {
		payload[k] = v
	}
	payload["dispatchEvidence"] = result
	if err = writer.Write(in.AbsoluteArtifact, payload); err != nil {
		result.Persisted = false
		return fail(err)
	}
	return result, nil
}
