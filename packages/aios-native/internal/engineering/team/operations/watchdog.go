package operations

import (
	"math"
	"strconv"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func text(v p.Value) string {
	if v.Nullish() {
		return ""
	}
	return strings.TrimSpace(v.String())
}

func fields(pairs ...p.Member) p.Value { return p.Obj(pairs...) }

func number(v p.Value, fallback p.Value) p.Value {
	n := v.Number()
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return fallback
	}
	return p.Num(n)
}

func integer(v p.Value, fallback float64) float64 {
	parsed := DecimalPrefix(text(v))
	if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 {
		return fallback
	}
	return math.Floor(parsed)
}

// DecimalPrefix preserves finite base-10 integer prefixes before individual
// operational options apply their own bounds and defaults.
func DecimalPrefix(raw string) float64 {
	raw = strings.TrimSpace(raw)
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

func unique(v p.Value) p.Value {
	out := p.Arr()
	seen := map[string]bool{}
	if v.Kind == p.ArrayKind {
		for _, item := range v.Items {
			s := text(item)
			if s != "" && !seen[s] {
				out.Items = append(out.Items, p.Str(s))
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
	return "aios team --resume " + session + " --retry-blocked --provider " + provider + " --workers " + p.Num(workers).String() + " --dry-run"
}

func RollbackCommand(session string) string {
	if session == "" {
		session = "<session-id>"
	}
	return "aios snapshot-rollback --session " + session + " --dry-run"
}

// WatchdogDecision projects weak observations to recommendations only. No value
// here is an owned process identity, termination barrier or automatic replay grant.
func WatchdogDecision(v p.Value) p.Value {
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
	threshold := number(v.Get("staleThresholdMinutes"), p.Num(30)).Num
	signals := fields(
		p.Field("commitAgeMinutes", number(v.Get("commitAgeMinutes"), p.Null())),
		p.Field("fileActivityAgeMinutes", number(v.Get("fileActivityAgeMinutes"), p.Null())),
		p.Field("logAgeMinutes", number(v.Get("logAgeMinutes"), p.Null())),
		p.Field("cpuState", p.Str(cpu)),
		p.Field("blockedJobs", p.Num(integer(v.Get("blockedJobs"), 0))),
		p.Field("rollbackArtifacts", p.Num(integer(v.Get("rollbackArtifacts"), 0))),
		p.Field("paused", p.Bool(v.Get("paused").Kind == p.BoolKind && v.Get("paused").Bool)),
	)
	result := func(decision, reason string, actions ...string) p.Value {
		a := p.Arr()
		for _, s := range actions {
			a.Items = append(a.Items, p.Str(s))
		}
		return fields(p.Field("decision", p.Str(decision)), p.Field("reason", p.Str(reason)), p.Field("signals", signals), p.Field("nextActions", a))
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
		stale = stale && (n.Kind == p.NullKind || n.Num >= threshold)
	}
	if stale && cpu == "dead" {
		return result("respawn", "all worker activity signals are stale and the worker process is dead", ResumeCommand(session, provider, workers))
	}
	return result("observe", "worker activity signals are fresh or inconclusive")
}

func WatchdogReadiness(v p.Value) p.Value {
	decision := strings.ToLower(text(p.First(v.Get("decision"), p.Str("observe"))))
	reason := text(v.Get("reason"))
	verdict := "blocked"
	blocked, warnings := p.Arr(), p.Arr()
	switch decision {
	case "observe":
		verdict = "ready"
	case "retry", "respawn":
		verdict = "warning"
		if reason == "" {
			reason = "watchdog recovery is recommended"
		}
		warnings = unique(p.Arr(p.Str(reason)))
	default:
		if decision == "" {
			decision = "blocked"
		}
		if reason == "" {
			reason = "watchdog recovery is blocked"
		}
		blocked = unique(p.Arr(p.Str(decision)))
		warnings = unique(p.Arr(p.Str(reason)))
	}
	return fields(
		p.Field("verdict", p.Str(verdict)),
		p.Field("blockedReasons", blocked),
		p.Field("warnings", warnings),
		p.Field("nextActions", unique(v.Get("nextActions"))),
		p.Field("evidence", p.Arr()),
	)
}
