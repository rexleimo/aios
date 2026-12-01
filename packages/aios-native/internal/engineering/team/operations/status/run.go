package status

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/hud"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Loop interface {
	Watch(context.Context, Render, j.Value) (int, error)
}
type Result struct {
	ExitCode int
	Result   j.Value
	Output   string
}
type Config struct {
	Read         func(context.Context, j.Value) (j.Value, error)
	Export       func(context.Context, j.Value, j.Value) (j.Value, error)
	DeathNotices func(context.Context, string) (string, error)
	Watchdog     func(context.Context, j.Value) (j.Value, error)
	Loop         Loop
	Now          func() time.Time
	Env          map[string]string
}

func duration(milliseconds float64) time.Duration {
	maximum := float64(math.MaxInt64 / int64(time.Millisecond))
	return time.Duration(math.Min(maximum, math.Max(1, milliseconds))) * time.Millisecond
}

func Run(ctx context.Context, raw j.Value, c Config) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if c.Read == nil {
		return Result{}, errors.New("canonical Team HUD operations host unavailable")
	}
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	session := text(j.First(raw.Get("sessionId"), raw.Get("resumeSessionId")))
	provider := text(raw.Get("provider"))
	preset := hud.Preset(j.First(raw.Get("preset"), j.Str("focused")))
	watch, fast, json := truth(raw.Get("watch")), truth(raw.Get("fast")), truth(raw.Get("json"))
	watchdog := truth(raw.Get("watchdog"))
	cadence := Cadence(raw.Get("intervalMs"), 1000)
	interval := cadence.Get("renderIntervalMs").Num
	minimal := fast && watch && !json && preset == "minimal"
	skillInput := j.Obj(j.Field("showSkillCandidates", j.Bool(truth(raw.Get("showSkillCandidates")))), j.Field("requestedSkillCandidateLimit", raw.Get("skillCandidateLimit")), j.Field("skillCandidateView", raw.Get("skillCandidateView")), j.Field("exportSkillCandidatePatchTemplate", j.Bool(truth(raw.Get("exportSkillCandidatePatchTemplate")))), j.Field("draftId", raw.Get("draftId")), j.Field("fastWatchMinimal", j.Bool(minimal)))
	skills := operations.StatusSkillOptions(skillInput)
	prefix := ""
	if watch && skills.Get("exportSkillCandidatePatchTemplate").Bool {
		prefix += "[warn] team status --watch is ignored when --export-skill-candidate-patch-template is set.\n"
		watch, minimal = false, false
		skillInput.Set("fastWatchMinimal", j.Bool(false))
		skills = operations.StatusSkillOptions(skillInput)
	}
	refreshMS := interval
	if minimal {
		refreshMS = math.Max(interval, 1000)
	}
	dataLabel := j.Num(refreshMS).JSString() + "ms"
	if adaptive := cadence.Get("adaptiveInterval"); object(adaptive) {
		dataLabel = cadence.Get("renderIntervalLabel").Text
		if minimal {
			dataLabel = "auto(" + j.Num(refreshMS).JSString() + "-" + j.Num(math.Max(refreshMS, adaptive.Get("maxIntervalMs").Num)).JSString() + "ms)"
		}
	}
	tracker := &StallTracker{Threshold: StalledThreshold(j.Str(c.Env["AIOS_WATCH_STALLED_MS"]))}
	latest := j.Value{Kind: j.Null}
	code := 0
	render := func(renderContext context.Context) (string, error) {
		if err := renderContext.Err(); err != nil {
			return "", err
		}
		state, err := c.Read(renderContext, j.Obj(j.Field("sessionId", j.Str(session)), j.Field("provider", j.Str(provider)), j.Field("fast", j.Bool(minimal)), j.Field("skillCandidateLimit", skills.Get("skillCandidateLimit")), j.Field("watchdog", j.Bool(watchdog)), j.Field("nowMs", j.Num(float64(now().UnixMilli())))))
		if err != nil {
			return "", err
		}
		state = reporting.CandidateFilter(state, skills.Get("draftId").Text)
		latest = state
		code = 0
		if text(state.Get("selection").Get("sessionId")) == "" {
			code = 1
		}
		if watchdog && !state.Get("watchdog").Truthy() {
			if c.Watchdog == nil {
				return "", errors.New("canonical Team watchdog observations binding unavailable")
			}
			observation, err := c.Watchdog(renderContext, j.Obj(j.Field("sessionId", j.First(state.Get("selection").Get("sessionId"), j.Str(session))), j.Field("provider", j.Str(provider))))
			if err != nil {
				return "", err
			}
			state.Set("watchdog", observation)
			latest = state
		}
		if json {
			encoded, err := j.Stringify(state, 2)
			if err != nil {
				return "", err
			}
			warning := ""
			if skills.Get("exportSkillCandidatePatchTemplate").Bool {
				warning = "[warn] team status --export-skill-candidate-patch-template is ignored when --json is set.\n"
			}
			return warning + string(encoded) + "\n", nil
		}
		options := j.Obj(j.Field("preset", j.Str(preset)))
		if watch {
			meta := WatchMeta(state, j.Obj(j.Field("renderIntervalMs", j.Num(interval)), j.Field("renderIntervalLabel", cadence.Get("renderIntervalLabel")), j.Field("dataRefreshMs", j.Num(refreshMS)), j.Field("dataRefreshLabel", j.Str(dataLabel)), j.Field("fast", j.Bool(minimal)), j.Field("nowMs", j.Num(float64(now().UnixMilli())))), now())
			stalled := tracker.Observe(state, float64(now().UnixMilli()))
			for _, key := range stalled.Keys() {
				meta.Set(key, stalled.Get(key))
			}
			options.Set("watchMeta", meta)
		}
		hudText := strings.TrimRightFunc(hud.Render(state, options), func(r rune) bool { return text16.TrimSpace(string(r)) == "" })
		candidateText := ""
		if skills.Get("showSkillCandidates").Bool {
			detail := clone(skills)
			detail.Set("limit", skills.Get("skillCandidateLimit"))
			detail.Set("standalone", j.Bool(skills.Get("skillCandidateView").Text == "detail"))
			candidateText = reporting.CandidateDetails(state, detail)
		}
		blocks := []string{hudText, candidateText}
		if skills.Get("skillCandidateView").Text == "detail" {
			blocks = []string{candidateText}
		}
		if watchdog && object(state.Get("watchdog")) {
			observation := state.Get("watchdog")
			readiness := ""
			if verdict := text(observation.Get("readiness").Get("verdict")); verdict != "" {
				readiness = " readiness=" + verdict
			}
			blocks = append(blocks, "Watchdog: decision="+observation.Get("decision").JSString()+readiness+" reason="+observation.Get("reason").JSString())
		}
		if !watch && c.DeathNotices != nil {
			line, err := c.DeathNotices(renderContext, text(j.First(state.Get("selection").Get("sessionId"), j.Str(session))))
			if err != nil {
				return "", err
			}
			blocks = append(blocks, line)
		}
		if !watch && skills.Get("exportSkillCandidatePatchTemplate").Bool {
			if c.Export == nil {
				return "", errors.New("canonical Team candidate template exporter binding unavailable")
			}
			artifact, err := c.Export(renderContext, state, skills)
			if err != nil {
				return "", err
			}
			message := "Skill candidate patch template export skipped: no session selected."
			if path := text(artifact.Get("artifactPath")); path != "" {
				message = "Skill candidate patch template artifact: " + path
			}
			blocks = append(blocks, message)
		}
		selected := []string{}
		for _, block := range blocks {
			if block != "" {
				selected = append(selected, block)
			}
		}
		return strings.Join(selected, "\n") + "\n", nil
	}
	if !watch || json {
		if watch && json {
			prefix += "[warn] team status --watch is ignored when --json is set.\n"
		}
		output, err := render(ctx)
		if err != nil {
			return Result{}, err
		}
		if !json {
			output += "\n"
		}
		return Result{ExitCode: code, Result: latest, Output: prefix + output}, nil
	}
	if c.Loop == nil {
		return Result{}, errors.New("canonical Team status watch loop binding unavailable")
	}
	if minimal {
		throttle := &Throttle{Render: render, Interval: duration(refreshMS), Now: now}
		render = throttle.Read
	}
	exit, err := c.Loop.Watch(ctx, render, j.Obj(j.Field("intervalMs", j.Num(interval)), j.Field("adaptiveInterval", cadence.Get("adaptiveInterval"))))
	if err != nil {
		return Result{}, err
	}
	return Result{ExitCode: exit, Result: latest, Output: prefix}, nil
}
func clone(value j.Value) j.Value {
	out := j.Obj()
	for _, key := range value.Keys() {
		out.Set(key, value.Get(key))
	}
	return out
}
