package journal

import (
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func sourceText(v j.Value, fallback string) string {
	if !v.Nullish() {
		if s := text16.TrimSpace(v.JSString()); s != "" {
			return s
		}
	}
	return fallback
}
func sourceNumber(v j.Value, minimum float64) float64 {
	if v.Kind != j.Number || math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
		return minimum
	}
	return math.Max(minimum, math.Floor(v.Num))
}
func sourceFinite(v j.Value) j.Value {
	if v.Kind == j.Number && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) {
		return v
	}
	return j.Value{Kind: j.Null}
}
func sourceStrings(v j.Value) j.Value {
	result := j.Arr()
	seen := map[string]bool{}
	if v.Kind == j.Array {
		for _, entry := range v.Items {
			s := sourceText(entry, "")
			if s != "" && !seen[s] {
				result.Items = append(result.Items, j.Str(s))
				seen[s] = true
			}
		}
	}
	return result
}
func sourceStage(v j.Value, optional bool) string {
	s := strings.ToLower(sourceText(v, ""))
	if optional && s == "" {
		return ""
	}
	switch s {
	case "research", "requirements", "planning", "development", "validation", "handoff":
		return s
	}
	return "development"
}
func sourceObject(v j.Value) bool { return v.Kind == j.Object || v.Kind == j.Array }
func spread(target *j.Value, v j.Value) {
	if v.Kind == j.Object {
		for _, key := range v.Keys() {
			target.Set(key, v.Get(key))
		}
	} else if v.Kind == j.Array {
		for index, value := range v.Items {
			target.Set(strconv.Itoa(index), value)
		}
	}
}
func fields(values map[string]j.Value) j.Value {
	v := j.Obj()
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		v.Set(key, values[key])
	}
	return v
}
func mapValue(v map[string]any) (j.Value, error) {
	raw, err := text16.Marshal(v)
	if err != nil {
		return j.Value{}, err
	}
	return j.Parse(raw)
}
func valueMap(v j.Value) (map[string]any, error) {
	raw, err := v.RawJSON()
	if err != nil {
		return nil, err
	}
	var result map[string]any
	err = text16.Unmarshal(raw, &result)
	return result, err
}

func SourcePacing(v j.Value) j.Value {
	if !sourceObject(v) {
		return j.Value{Kind: j.Null}
	}
	spend := j.Arr()
	if raw := v.Get("quota").Get("spend"); raw.Kind == j.Array {
		for _, entry := range raw.Items {
			ts, slots := entry.Get("ts").JSNumber(), entry.Get("slots").JSNumber()
			if !math.IsNaN(ts) && !math.IsNaN(slots) && !math.IsInf(ts, 0) && !math.IsInf(slots, 0) {
				spend.Items = append(spend.Items, j.Obj(j.Field("ts", j.Num(ts)), j.Field("slots", j.Num(slots))))
			}
		}
	}
	cadence, decision := j.Value{Kind: j.Null}, j.Value{Kind: j.Null}
	if c := v.Get("cadence"); sourceObject(c) {
		class := j.Value{Kind: j.Null}
		if text := sourceText(c.Get("cadenceClass"), ""); text != "" {
			class = j.Str(text)
		}
		cadence = j.Obj(j.Field("cadenceClass", class), j.Field("delayMs", j.Num(sourceNumber(c.Get("delayMs"), 0))), j.Field("untilMs", sourceFinite(c.Get("untilMs"))))
	}
	if d := v.Get("lastDecision"); sourceObject(d) {
		class := j.Value{Kind: j.Null}
		if text := sourceText(d.Get("cadenceClass"), ""); text != "" {
			class = j.Str(text)
		}
		decision = j.Obj(j.Field("action", j.Str(sourceText(d.Get("action"), ""))), j.Field("reasonCode", j.Str(sourceText(d.Get("reasonCode"), ""))), j.Field("nextWakeMs", j.Num(sourceNumber(d.Get("nextWakeMs"), 0))), j.Field("cadenceClass", class))
	}
	return j.Obj(j.Field("quota", j.Obj(j.Field("spend", spend))), j.Field("cadence", cadence), j.Field("consecutiveNoop", j.Num(sourceNumber(v.Get("consecutiveNoop"), 0))), j.Field("lastDecision", decision))
}
func SourceWorktree(v j.Value) j.Value {
	result := j.Obj(j.Field("enabled", j.Bool(v.Get("enabled").Kind == j.Boolean && v.Get("enabled").Bool)))
	for _, key := range []string{"baseRef", "path", "workspacePath", "initialHead", "cleanupReason"} {
		fallback := ""
		if key == "baseRef" {
			fallback = "HEAD"
		}
		if key == "cleanupReason" {
			result.Set("preserved", j.Bool(v.Get("preserved").Kind == j.Boolean && v.Get("preserved").Bool))
		}
		result.Set(key, j.Str(sourceText(v.Get(key), fallback)))
	}
	return result
}
func SourceSummary(v j.Value, now time.Time) (j.Value, error) {
	session := sourceText(v.Get("sessionId"), "")
	if session == "" {
		return j.Value{}, fmt.Errorf("solo run summary requires sessionId")
	}
	result := j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("kind", j.Str("solo-harness.run-summary")), j.Field("sessionId", j.Str(session)))
	for _, entry := range []struct{ key, fallback string }{{"objective", ""}, {"status", "running"}, {"provider", "codex"}, {"clientId", "codex-cli"}, {"profile", "standard"}} {
		result.Set(entry.key, j.Str(sourceText(v.Get(entry.key), entry.fallback)))
	}
	for _, key := range []string{"aiosRootDir", "workspaceRoot"} {
		s := sourceText(v.Get(key), "")
		if s != "" {
			absolute, err := filepath.Abs(s)
			if err != nil {
				return j.Value{}, err
			}
			s = absolute
		}
		result.Set(key, j.Str(s))
	}
	result.Set("iterationCount", j.Num(sourceNumber(v.Get("iterationCount"), 0)))
	result.Set("lastIteration", j.Num(sourceNumber(v.Get("lastIteration"), 0)))
	result.Set("lastOutcome", j.Str(sourceText(v.Get("lastOutcome"), "")))
	result.Set("lastFailureClass", j.Str(sourceText(v.Get("lastFailureClass"), "none")))
	result.Set("lastStage", j.Str(sourceStage(v.Get("lastStage"), true)))
	result.Set("latestEvidence", sourceStrings(v.Get("latestEvidence")))
	result.Set("stopRequested", j.Bool(v.Get("stopRequested").Kind == j.Boolean && v.Get("stopRequested").Bool))
	backoff := j.Obj(j.Field("consecutiveInfraFailures", j.Num(0)), j.Field("nextDelayMs", j.Num(0)), j.Field("until", j.Value{Kind: j.Null}))
	spread(&backoff, v.Get("backoff"))
	result.Set("backoff", backoff)
	result.Set("pacing", SourcePacing(v.Get("pacing")))
	result.Set("worktree", SourceWorktree(v.Get("worktree")))
	continuity := j.Obj()
	for _, key := range []string{"markdownPath", "jsonPath"} {
		continuity.Set(key, j.Str(sourceText(v.Get("continuity").Get(key), "")))
	}
	result.Set("continuity", continuity)
	stamp := now.UTC().Format("2006-01-02T15:04:05.000Z")
	result.Set("createdAt", j.Str(sourceText(v.Get("createdAt"), stamp)))
	result.Set("updatedAt", j.Str(sourceText(v.Get("updatedAt"), stamp)))
	return result, nil
}
func SourceIteration(v j.Value, now time.Time) (j.Value, error) {
	session := sourceText(v.Get("sessionId"), "")
	if session == "" {
		return j.Value{}, fmt.Errorf("solo iteration outcome requires sessionId")
	}
	result := fields(map[string]j.Value{"schemaVersion": j.Num(1), "kind": j.Str("solo-harness.iteration"), "sessionId": j.Str(session), "iteration": j.Num(sourceNumber(v.Get("iteration"), 1)), "stage": j.Str(sourceStage(v.Get("stage"), false)), "shouldStop": j.Bool(v.Get("shouldStop").Kind == j.Boolean && v.Get("shouldStop").Bool)})
	for key, fallback := range map[string]string{"outcome": "failed", "summary": "No summary recorded.", "nextAction": "", "failureClass": "none", "backoffAction": "none", "checkpointStatus": "running", "createdAt": now.UTC().Format("2006-01-02T15:04:05.000Z")} {
		result.Set(key, j.Str(sourceText(v.Get(key), fallback)))
	}
	for _, key := range []string{"evidence", "keyChanges", "keyLearnings"} {
		result.Set(key, sourceStrings(v.Get(key)))
	}
	return result, nil
}

func (s Store) AppendSource(v j.Value, entries []any) (map[string]any, error) {
	now, _ := time.Parse(time.RFC3339Nano, s.now())
	normalized, err := SourceIteration(v, now)
	if err != nil {
		return nil, err
	}
	filename := IterationFilename(normalized.Get("iteration"), false)
	if err = s.appendRecord(filename, normalized, entries); err != nil {
		return nil, err
	}
	return map[string]any{"outcome": normalized, "iterationPath": filepath.Join(s.Dir(), filename), "logPath": filepath.Join(s.Dir(), strings.TrimSuffix(filename, ".json")+".log.jsonl")}, nil
}
