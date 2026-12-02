package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"strings"
	"time"
)

func object(value any) map[string]any {
	b, _ := p.MarshalJSONValue(value)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	if m == nil {
		m = map[string]any{}
	}
	return m
}
func decode[T any](value any) T {
	var out T
	b, _ := json.Marshal(value)
	_ = json.Unmarshal(b, &out)
	return out
}
func number(value any) int {
	switch n := value.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}
func (d Dependencies) persist(ctx context.Context, summary map[string]any, i scheduling.Iteration, turn Turn) (map[string]any, error) {
	checkpoint, err := d.Context.Checkpoint(ctx, summary, i)
	if err != nil {
		return nil, err
	}
	logs := []any{}
	if strings.TrimSpace(turn.Prompt) != "" {
		logs = append(logs, map[string]any{"ts": d.Store.Now().UTC().Format("2006-01-02T15:04:05.000Z"), "kind": "prompt", "text": turn.Prompt})
	}
	if strings.TrimSpace(turn.Raw) != "" {
		logs = append(logs, map[string]any{"ts": d.Store.Now().UTC().Format("2006-01-02T15:04:05.000Z"), "kind": "response", "text": turn.Raw})
	}
	for _, entry := range turn.Logs {
		if entry != nil {
			switch entry.(type) {
			case map[string]any, []any:
				logs = append(logs, entry)
			}
		}
	}
	logs = append(logs, CheckpointLog(checkpoint, i, d.Store.Now()))
	if err = d.Store.Append(i, logs); err != nil {
		return nil, err
	}
	// The source reads summary.objective only after committing the iteration and
	// log. A missing summary must leave those files and the old projections intact.
	if summary == nil {
		return nil, errors.New("Cannot read properties of null (reading 'objective')")
	}
	if err = d.Context.Continuity(ctx, scheduling.Text(summary["objective"]), i); err != nil {
		return nil, err
	}
	next := journal.CopySummary(summary)
	now, err := time.Parse(time.RFC3339Nano, i.CreatedAt)
	if err != nil {
		now = d.Clock.Now()
	}
	next["backoff"] = object(scheduling.NextBackoff(decode[scheduling.Backoff](summary["backoff"]), i, now))
	next["status"] = scheduling.RunStatus(i)
	next["iterationCount"] = i.Iteration
	next["lastIteration"] = i.Iteration
	next["lastOutcome"] = i.Outcome
	next["lastFailureClass"] = i.FailureClass
	next["lastStage"] = i.Stage
	next["latestEvidence"] = i.Evidence
	next["stopRequested"] = false
	next["updatedAt"] = i.CreatedAt
	return d.Store.WriteSummary(next)
}

// PersistIterationState exposes the same ordered commit used by the loop to
// retained public adapters. Callers provide a normalized source outcome and
// canonical Context/Store/Clock dependencies; no provider output is replayed.
func (d Dependencies) PersistIterationState(ctx context.Context, summary map[string]any, i scheduling.Iteration, turn Turn) (map[string]any, error) {
	return d.persist(ctx, summary, i, turn)
}
