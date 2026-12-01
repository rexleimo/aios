package entropy

import (
	"context"
	"fmt"
	"math"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/lifecycle/govern/entropy"
)

type canonicalEvidence struct{ data *store.Store }

func sequence(row contextdb.Record) (int64, error) {
	switch value := row["seq"].(type) {
	case int:
		if value > 0 {
			return int64(value), nil
		}
	case int64:
		if value > 0 {
			return value, nil
		}
	case float64:
		if value > 0 && value < math.MaxInt64 && value == math.Trunc(value) {
			return int64(value), nil
		}
	}
	return 0, fmt.Errorf("canonical entropy writer returned invalid sequence")
}
func (e canonicalEvidence) AppendEvent(ctx context.Context, event domain.Event) (int64, error) {
	row, err := e.data.AppendEvent(ctx, contextdb.Record{"sessionId": event.SessionID, "role": event.Role, "kind": event.Kind, "text": event.Text, "refs": event.Refs, "turn": contextdb.Record{"turnId": event.TurnID, "turnType": "system-maintenance", "environment": "entropy-gc", "hindsightStatus": "na", "outcome": "success", "nextStateRefs": event.NextStateRefs}})
	if err != nil {
		return 0, err
	}
	return sequence(row)
}
func (e canonicalEvidence) WriteCheckpoint(ctx context.Context, checkpoint domain.Checkpoint) (int64, error) {
	row, err := e.data.WriteCheckpoint(ctx, contextdb.Record{"sessionId": checkpoint.SessionID, "summary": checkpoint.Summary, "status": checkpoint.Status, "nextActions": checkpoint.NextActions, "artifacts": checkpoint.Artifacts, "telemetry": contextdb.Record{"verification": contextdb.Record{"result": checkpoint.VerificationResult, "evidence": checkpoint.VerificationEvidence}, "retryCount": 0, "elapsedMs": 0, "cost": contextdb.Record{}}})
	if err != nil {
		return 0, err
	}
	return sequence(row)
}
