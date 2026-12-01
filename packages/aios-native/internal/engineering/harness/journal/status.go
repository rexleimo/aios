package journal

import "math"

func numeric(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	}
	return 0, false
}
func (s Store) Status(summary map[string]any) (map[string]any, error) {
	if summary == nil {
		return nil, nil
	}
	control, err := s.ReadControl()
	if err != nil {
		return nil, err
	}
	result := map[string]any{}
	for _, key := range []string{"sessionId", "objective", "status", "provider", "profile", "iterationCount", "lastIteration", "lastOutcome", "lastFailureClass", "lastStage", "latestEvidence", "worktree", "updatedAt"} {
		result[key] = summary[key]
	}
	delay := 0.0
	if n, ok := numeric(object(summary["backoff"])["nextDelayMs"]); ok {
		delay = n
	}
	result["nextDelayMs"] = delay
	result["pacing"] = nil
	if value := summary["pacing"]; value != nil {
		pacing := object(value)
		cadence := object(pacing["cadence"])
		decision := pacing["lastDecision"]
		class := cadence["cadenceClass"]
		if class == "" {
			class = nil
		}
		var until any
		if n, ok := numeric(cadence["untilMs"]); ok {
			until = n
		}
		noops := 0.0
		if n, ok := numeric(pacing["consecutiveNoop"]); ok {
			noops = n
		}
		var quota any
		switch spend := object(pacing["quota"])["spend"].(type) {
		case []any:
			quota = map[string]any{"spendCount": len(spend)}
		}
		result["pacing"] = map[string]any{"lastDecision": decision, "cadenceClass": class, "cadenceUntilMs": until, "consecutiveNoop": noops, "quota": quota}
	}
	result["stopRequested"] = control["stopRequested"] == true || summary["stopRequested"] == true
	continuity := object(summary["continuity"])
	result["continuitySummaryPath"] = text(continuity, "markdownPath", "")
	result["continuityJsonPath"] = text(continuity, "jsonPath", "")
	result["hookEventsPath"] = RelativePath(s.WorkspaceRoot, s.Paths()["hookEventsPath"])
	return result, nil
}
