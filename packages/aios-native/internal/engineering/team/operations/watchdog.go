package operations

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"math"
	"strconv"
	"strings"
)

func text(v j.Value) string {
	if v.Nullish() {
		return ""
	}
	return text16.TrimSpace(v.JSString())
}
func fields(pairs ...j.Member) j.Value { return j.Obj(pairs...) }
func number(v j.Value, fallback j.Value) j.Value {
	n := v.JSNumber()
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return fallback
	}
	return j.Num(n)
}
func integer(v j.Value, fallback float64) float64 {
	parsed := DecimalPrefix(text(v))
	if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 {
		return fallback
	}
	return math.Floor(parsed)
}

// DecimalPrefix preserves finite JavaScript parseInt(value, 10) results before
// individual operational options apply their own bounds and defaults.
func DecimalPrefix(raw string) float64 {
	raw = text16.TrimSpace(raw)
	end := 0
	for n, r := range raw {
		if n == 0 && (r == '+' || r == '-') {
			end = n + 1
			continue
		}
		if r < '0' || r > '9' {
			break
		}
		end = n + 1
	}
	if end == 0 {
		return math.NaN()
	}
	value, err := strconv.ParseFloat(raw[:end], 64)
	if err != nil {
		return math.NaN()
	}
	return value
}
func unique(v j.Value) j.Value {
	out := j.Arr()
	seen := map[string]bool{}
	if v.Kind == j.Array {
		for _, item := range v.Items {
			s := text(item)
			if s != "" && !seen[s] {
				out.Items = append(out.Items, j.Str(s))
				seen[s] = true
			}
		}
	}
	return out
}

func ResumeCommand(session, provider string, workers float64) string {
	if session == "" {
		session = "<session-id>"
	}
	return "aios team --resume " + session + " --retry-blocked --provider " + provider + " --workers " + j.Num(workers).JSString() + " --dry-run"
}
func RollbackCommand(session string) string {
	if session == "" {
		session = "<session-id>"
	}
	return "aios snapshot-rollback --session " + session + " --dry-run"
}

// WatchdogDecision projects weak observations to recommendations only. No value
// here is an owned process identity, termination barrier or automatic replay grant.
func WatchdogDecision(v j.Value) j.Value {
	session, provider, cpu := text(v.Get("sessionId")), text(v.Get("provider")), text(v.Get("cpuState"))
	if provider == "" {
		provider = "codex"
	}
	if cpu == "" {
		cpu = "unknown"
	}
	workers := integer(v.Get("workers"), 2)
	if workers == 0 {
		workers = 2
	}
	threshold := number(v.Get("staleThresholdMinutes"), j.Num(30)).Num
	signals := fields(j.Field("commitAgeMinutes", number(v.Get("commitAgeMinutes"), j.Value{Kind: j.Null})), j.Field("fileActivityAgeMinutes", number(v.Get("fileActivityAgeMinutes"), j.Value{Kind: j.Null})), j.Field("logAgeMinutes", number(v.Get("logAgeMinutes"), j.Value{Kind: j.Null})), j.Field("cpuState", j.Str(cpu)), j.Field("blockedJobs", j.Num(integer(v.Get("blockedJobs"), 0))), j.Field("rollbackArtifacts", j.Num(integer(v.Get("rollbackArtifacts"), 0))), j.Field("paused", j.Bool(v.Get("paused").Kind == j.Boolean && v.Get("paused").Bool)))
	result := func(decision, reason string, actions ...string) j.Value {
		a := j.Arr()
		for _, s := range actions {
			a.Items = append(a.Items, j.Str(s))
		}
		return fields(j.Field("decision", j.Str(decision)), j.Field("reason", j.Str(reason)), j.Field("signals", signals), j.Field("nextActions", a))
	}
	if signals.Get("paused").Bool {
		return result("pause", "pause file is present; recovery actions are suspended", "Remove the session .pause file to resume watchdog recovery.")
	}
	if signals.Get("blockedJobs").Num > 0 {
		if signals.Get("rollbackArtifacts").Num > 0 {
			return result("rollback", "blocked jobs have pre-mutation rollback artifacts available", RollbackCommand(session), ResumeCommand(session, provider, workers))
		}
		return result("retry", "blocked jobs detected without rollback artifacts", ResumeCommand(session, provider, workers))
	}
	stale := true
	for _, key := range []string{"commitAgeMinutes", "fileActivityAgeMinutes", "logAgeMinutes"} {
		n := signals.Get(key)
		stale = stale && (n.Kind == j.Null || n.Num >= threshold)
	}
	if stale && cpu == "dead" {
		return result("respawn", "all worker activity signals are stale and the worker process is dead", ResumeCommand(session, provider, workers))
	}
	return result("observe", "worker activity signals are fresh or inconclusive")
}
func WatchdogReadiness(v j.Value) j.Value {
	decision := strings.ToLower(text(j.First(v.Get("decision"), j.Str("observe"))))
	reason := text(v.Get("reason"))
	verdict := "blocked"
	blocked, warnings := j.Arr(), j.Arr()
	switch decision {
	case "observe":
		verdict = "ready"
	case "retry", "respawn":
		verdict = "warning"
		if reason == "" {
			reason = "watchdog recovery is recommended"
		}
		warnings = unique(j.Arr(j.Str(reason)))
	default:
		if decision == "" {
			decision = "blocked"
		}
		if reason == "" {
			reason = "watchdog recovery is blocked"
		}
		blocked = unique(j.Arr(j.Str(decision)))
		warnings = unique(j.Arr(j.Str(reason)))
	}
	return fields(j.Field("verdict", j.Str(verdict)), j.Field("blockedReasons", blocked), j.Field("warnings", warnings), j.Field("nextActions", unique(v.Get("nextActions"))), j.Field("evidence", j.Arr()))
}
