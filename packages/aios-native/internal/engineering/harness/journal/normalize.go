package journal

import (
	"encoding/json"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func sourceText(v p.Value, fallback string) string {
	if !v.Nullish() {
		if s := strings.TrimSpace(v.String()); s != "" {
			return s
		}
	}
	return fallback
}
func sourceNumber(v p.Value, minimum float64) float64 {
	if v.Kind != p.NumberKind || math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
		return minimum
	}
	return math.Max(minimum, math.Floor(v.Num))
}
func sourceFinite(v p.Value) p.Value {
	if v.Kind == p.NumberKind && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) {
		return v
	}
	return p.Null()
}
func sourceStrings(v p.Value) p.Value {
	result := p.Arr()
	seen := map[string]bool{}
	if v.Kind == p.ArrayKind {
		for _, entry := range v.Items {
			s := sourceText(entry, "")
			if s != "" && !seen[s] {
				result.Items = append(result.Items, p.Str(s))
				seen[s] = true
			}
		}
	}
	return result
}
func sourceStage(v p.Value, optional bool) string {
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
func sourceObject(v p.Value) bool { return v.Kind == p.ObjectKind || v.Kind == p.ArrayKind }
func spread(target *p.Value, v p.Value) {
	if v.Kind == p.ObjectKind {
		for _, key := range v.Keys() {
			target.Set(key, v.Get(key))
		}
	} else if v.Kind == p.ArrayKind {
		for index, value := range v.Items {
			target.Set(strconv.Itoa(index), value)
		}
	}
}
func fields(values map[string]p.Value) p.Value {
	v := p.Obj()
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
func mapValue(v map[string]any) (p.Value, error) {
	raw, err := p.MarshalJSONValue(v)
	if err != nil {
		return p.Value{}, err
	}
	return p.Parse(raw)
}
func valueMap(v p.Value) (map[string]any, error) {
	raw, err := v.RawJSON()
	if err != nil {
		return nil, err
	}
	var result map[string]any
	err = json.Unmarshal(raw, &result)
	return result, err
}

func SourcePacing(v p.Value) p.Value {
	if !sourceObject(v) {
		return p.Null()
	}
	spend := p.Arr()
	if raw := v.Get("quota").Get("spend"); raw.Kind == p.ArrayKind {
		for _, entry := range raw.Items {
			ts, slots := entry.Get("ts").Number(), entry.Get("slots").Number()
			if !math.IsNaN(ts) && !math.IsNaN(slots) && !math.IsInf(ts, 0) && !math.IsInf(slots, 0) {
				spend.Items = append(spend.Items, p.Obj(p.Field("ts", p.Num(ts)), p.Field("slots", p.Num(slots))))
			}
		}
	}
	cadence, decision := p.Null(), p.Null()
	if c := v.Get("cadence"); sourceObject(c) {
		class := p.Null()
		if text := sourceText(c.Get("cadenceClass"), ""); text != "" {
			class = p.Str(text)
		}
		cadence = p.Obj(p.Field("cadenceClass", class), p.Field("delayMs", p.Num(sourceNumber(c.Get("delayMs"), 0))), p.Field("untilMs", sourceFinite(c.Get("untilMs"))))
	}
	if d := v.Get("lastDecision"); sourceObject(d) {
		class := p.Null()
		if text := sourceText(d.Get("cadenceClass"), ""); text != "" {
			class = p.Str(text)
		}
		decision = p.Obj(p.Field("action", p.Str(sourceText(d.Get("action"), ""))), p.Field("reasonCode", p.Str(sourceText(d.Get("reasonCode"), ""))), p.Field("nextWakeMs", p.Num(sourceNumber(d.Get("nextWakeMs"), 0))), p.Field("cadenceClass", class))
	}
	return p.Obj(p.Field("quota", p.Obj(p.Field("spend", spend))), p.Field("cadence", cadence), p.Field("consecutiveNoop", p.Num(sourceNumber(v.Get("consecutiveNoop"), 0))), p.Field("lastDecision", decision))
}
func SourceWorktree(v p.Value) p.Value {
	result := p.Obj(p.Field("enabled", p.Bool(v.Get("enabled").Kind == p.BoolKind && v.Get("enabled").Bool)))
	for _, key := range []string{"baseRef", "path", "workspacePath", "initialHead", "cleanupReason"} {
		fallback := ""
		if key == "baseRef" {
			fallback = "HEAD"
		}
		if key == "cleanupReason" {
			result.Set("preserved", p.Bool(v.Get("preserved").Kind == p.BoolKind && v.Get("preserved").Bool))
		}
		result.Set(key, p.Str(sourceText(v.Get(key), fallback)))
	}
	return result
}
func SourceSummary(v p.Value, now time.Time) (p.Value, error) {
	session := sourceText(v.Get("sessionId"), "")
	if session == "" {
		return p.Value{}, fmt.Errorf("solo run summary requires sessionId")
	}
	result := p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("kind", p.Str("solo-harness.run-summary")), p.Field("sessionId", p.Str(session)))
	for _, entry := range []struct{ key, fallback string }{{"objective", ""}, {"status", "running"}, {"provider", "codex"}, {"clientId", "codex-cli"}, {"profile", "standard"}} {
		result.Set(entry.key, p.Str(sourceText(v.Get(entry.key), entry.fallback)))
	}
	for _, key := range []string{"aiosRootDir", "workspaceRoot"} {
		s := sourceText(v.Get(key), "")
		if s != "" {
			absolute, err := filepath.Abs(s)
			if err != nil {
				return p.Value{}, err
			}
			s = absolute
		}
		result.Set(key, p.Str(s))
	}
	result.Set("iterationCount", p.Num(sourceNumber(v.Get("iterationCount"), 0)))
	result.Set("lastIteration", p.Num(sourceNumber(v.Get("lastIteration"), 0)))
	result.Set("lastOutcome", p.Str(sourceText(v.Get("lastOutcome"), "")))
	result.Set("lastFailureClass", p.Str(sourceText(v.Get("lastFailureClass"), "none")))
	result.Set("lastStage", p.Str(sourceStage(v.Get("lastStage"), true)))
	result.Set("latestEvidence", sourceStrings(v.Get("latestEvidence")))
	result.Set("stopRequested", p.Bool(v.Get("stopRequested").Kind == p.BoolKind && v.Get("stopRequested").Bool))
	backoff := p.Obj(p.Field("consecutiveInfraFailures", p.Num(0)), p.Field("nextDelayMs", p.Num(0)), p.Field("until", p.Null()))
	spread(&backoff, v.Get("backoff"))
	result.Set("backoff", backoff)
	result.Set("pacing", SourcePacing(v.Get("pacing")))
	result.Set("worktree", SourceWorktree(v.Get("worktree")))
	continuity := p.Obj()
	for _, key := range []string{"markdownPath", "jsonPath"} {
		continuity.Set(key, p.Str(sourceText(v.Get("continuity").Get(key), "")))
	}
	result.Set("continuity", continuity)
	stamp := now.UTC().Format("2006-01-02T15:04:05.000Z")
	result.Set("createdAt", p.Str(sourceText(v.Get("createdAt"), stamp)))
	result.Set("updatedAt", p.Str(sourceText(v.Get("updatedAt"), stamp)))
	return result, nil
}
func SourceIteration(v p.Value, now time.Time) (p.Value, error) {
	session := sourceText(v.Get("sessionId"), "")
	if session == "" {
		return p.Value{}, fmt.Errorf("solo iteration outcome requires sessionId")
	}
	result := fields(map[string]p.Value{"schemaVersion": p.Num(1), "kind": p.Str("solo-harness.iteration"), "sessionId": p.Str(session), "iteration": p.Num(sourceNumber(v.Get("iteration"), 1)), "stage": p.Str(sourceStage(v.Get("stage"), false)), "shouldStop": p.Bool(v.Get("shouldStop").Kind == p.BoolKind && v.Get("shouldStop").Bool)})
	for key, fallback := range map[string]string{"outcome": "failed", "summary": "No summary recorded.", "nextAction": "", "failureClass": "none", "backoffAction": "none", "checkpointStatus": "running", "createdAt": now.UTC().Format("2006-01-02T15:04:05.000Z")} {
		result.Set(key, p.Str(sourceText(v.Get(key), fallback)))
	}
	for _, key := range []string{"evidence", "keyChanges", "keyLearnings"} {
		result.Set(key, sourceStrings(v.Get(key)))
	}
	return result, nil
}

func (s Store) AppendSource(v p.Value, entries []any) (map[string]any, error) {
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
