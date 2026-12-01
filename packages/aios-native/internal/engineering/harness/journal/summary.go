package journal

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
	"time"
)

func clone(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
func text(m map[string]any, key, fallback string) string {
	raw, err := text16.Marshal(m[key])
	if err != nil {
		return fallback
	}
	value, err := j.Parse(raw)
	if err != nil {
		return fallback
	}
	return sourceText(value, fallback)
}
func object(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}
func (s Store) NormalizeSummary(in map[string]any) (map[string]any, error) {
	v, err := mapValue(in)
	if err != nil {
		return nil, err
	}
	now, _ := time.Parse(time.RFC3339Nano, s.now())
	normalized, err := SourceSummary(v, now)
	if err != nil {
		return nil, err
	}
	return valueMap(normalized)
}
func (s Store) Summary() (map[string]any, error) {
	if sourceText(j.Str(s.Session), "") == "" {
		return nil, nil
	}
	raw := ReadJSON(s.Paths()["summaryPath"])
	if !raw.Truthy() {
		return nil, nil
	}
	now, _ := time.Parse(time.RFC3339Nano, s.now())
	value, err := SourceSummary(raw, now)
	if err != nil {
		return nil, err
	}
	return valueMap(value)
}
func (s Store) WriteSummary(m map[string]any) (map[string]any, error) {
	result, err := s.NormalizeSummary(m)
	if err != nil {
		return nil, err
	}
	if err = s.Write("run-summary.json", result); err != nil {
		return nil, err
	}
	return result, nil
}
func (s Store) Control(stop bool, reason string) (map[string]any, error) {
	var requested any
	if stop {
		requested = s.now()
	}
	m := map[string]any{"schemaVersion": 1, "kind": "solo-harness.control", "sessionId": s.Session, "stopRequested": stop, "reason": strings.TrimSpace(reason), "requestedAt": requested, "updatedAt": s.now()}
	return s.WriteControl(m)
}
func (s Store) Consistency(summary map[string]any) (map[string]any, error) {
	if summary == nil {
		return nil, nil
	}
	latest, err := s.Latest()
	if err != nil {
		return nil, err
	}
	ledger := map[string]any{"lastIteration": 0, "lastOutcome": "", "lastFailureClass": "none", "lastStage": ""}
	if latest != nil {
		ledger["lastIteration"] = latest.Iteration
		ledger["lastOutcome"] = latest.Outcome
		ledger["lastFailureClass"] = latest.Failure
		ledger["lastStage"] = latest.Stage
	}
	drift := []string{}
	projected := map[string]any{}
	for _, k := range []string{"iterationCount", "lastIteration", "lastOutcome", "lastFailureClass", "lastStage"} {
		projected[k] = summary[k]
		l := k
		if k == "iterationCount" {
			l = "lastIteration"
		}
		if k == "iterationCount" || k == "lastIteration" {
			left, valid := numeric(summary[k])
			right, _ := numeric(ledger[l])
			if !valid || left != right {
				drift = append(drift, k)
			}
		} else {
			left, valid := summary[k].(string)
			right, _ := ledger[l].(string)
			if !valid || left != right {
				drift = append(drift, k)
			}
		}
	}
	if latest != nil && latest.Unreadable {
		drift = append(drift, "ledgerRecordUnreadable")
	}
	return map[string]any{"schemaVersion": 1, "kind": "solo-run-summary-consistency.v1", "sessionId": summary["sessionId"], "consistent": len(drift) == 0, "driftFields": drift, "ledger": ledger, "projected": projected}, nil
}
func CopySummary(m map[string]any) map[string]any { return clone(m) }
