package lifecycle

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"time"
)

// CheckpointLog is the source journal projection, not a Provider receipt.
func CheckpointLog(result any, outcome scheduling.Iteration, now time.Time) map[string]any {
	value := object(result)
	status := "skipped"
	if value["persisted"] == true {
		status = "persisted"
	}
	reason := scheduling.Text(value["reason"])
	if reason == "" {
		reason = scheduling.Text(value["error"])
	}
	stage := outcome.Stage
	if stage == "" {
		stage = "development"
	}
	return map[string]any{"ts": now.UTC().Format("2006-01-02T15:04:05.000Z"), "kind": "checkpoint", "stage": stage, "status": status, "checkpointId": scheduling.Text(value["checkpointId"]), "reason": reason}
}
