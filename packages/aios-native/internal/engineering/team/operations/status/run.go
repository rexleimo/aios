package status

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/hud"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type Loop interface {
	Watch(context.Context, Render, p.Value) (int, error)
}

type Result struct {
	ExitCode int
	Result   p.Value
	Output   string
}

type Config struct {
	Read         func(context.Context, p.Value) (p.Value, error)
	Export       func(context.Context, p.Value, p.Value) (p.Value, error)
	DeathNotices func(context.Context, string) (string, error)
	Watchdog     func(context.Context, p.Value) (p.Value, error)
	Loop         Loop
	Now          func() time.Time
	Env          map[string]string
}

func duration(milliseconds float64) time.Duration {
	maximum := float64(math.MaxInt64 / int64(time.Millisecond))
	return time.Duration(math.Min(maximum, math.Max(1, milliseconds))) * time.Millisecond
}

func Run(ctx context.Context, raw p.Value, c Config) (Result, error) {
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
	session := text(p.First(raw.Get("sessionId"), raw.Get("resumeSessionId")))
	provider := text(raw.Get("provider"))
	preset := hud.Preset(p.First(raw.Get("preset"), p.Str("focused")))
	watch, fast, json := truth(raw.Get("watch")), truth(raw.Get("fast")), truth(raw.Get("json"))
	watchdog := truth(raw.Get("watchdog"))
	cadence := Cadence(raw.Get("intervalMs"), 1000)
	interval := cadence.Get("renderIntervalMs").Num
	minimal := fast && watch && !json && preset == "minimal"
	skillInput := p.Obj(
		p.Field("showSkillCandidates", p.Bool(truth(raw.Get("showSkillCandidates")))),
		p.Field("requestedSkillCandidateLimit", raw.Get("skillCandidateLimit")),
		p.Field("skillCandidateView", raw.Get("skillCandidateView")),
		p.Field("exportSkillCandidatePatchTemplate", p.Bool(truth(raw.Get("exportSkillCandidatePatchTemplate")))),
		p.Field("draftId", raw.Get("draftId")),
		p.Field("fastWatchMinimal", p.Bool(minimal)),
	)
	skills := operations.StatusSkillOptions(skillInput)
	prefix := ""
	if watch && skills.Get("exportSkillCandidatePatchTemplate").Bool {
		prefix += "[warn] team status --watch is ignored when --export-skill-candidate-patch-template is set.\n"
		watch, minimal = false, false
		skillInput.Set("fastWatchMinimal", p.Bool(false))
		skills = operations.StatusSkillOptions(skillInput)
	}
	refreshMS := interval
	if minimal {
		refreshMS = math.Max(interval, 1000)
	}
	dataLabel := p.Num(refreshMS).String() + "ms"
	if adaptive := cadence.Get("adaptiveInterval"); object(adaptive) {
		dataLabel = cadence.Get("renderIntervalLabel").Text
		if minimal {
			dataLabel = "auto(" + p.Num(refreshMS).String() + "-" + p.Num(math.Max(refreshMS, adaptive.Get("maxIntervalMs").Num)).String() + "ms)"
		}
	}
	tracker := &StallTracker{Threshold: StalledThreshold(p.Str(c.Env["AIOS_WATCH_STALLED_MS"]))}
	latest := p.Null()
	code := 0
	render := func(renderContext context.Context) (string, error) {
		if err := renderContext.Err(); err != nil {
			return "", err
		}
		state, err := c.Read(renderContext, p.Obj(
			p.Field("sessionId", p.Str(session)),
			p.Field("provider", p.Str(provider)),
			p.Field("fast", p.Bool(minimal)),
			p.Field("skillCandidateLimit", skills.Get("skillCandidateLimit")),
			p.Field("watchdog", p.Bool(watchdog)),
			p.Field("nowMs", p.Num(float64(now().UnixMilli()))),
		))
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
			observation, err := c.Watchdog(renderContext, p.Obj(
				p.Field("sessionId", p.First(state.Get("selection").Get("sessionId"), p.Str(session))),
				p.Field("provider", p.Str(provider)),
			))
			if err != nil {
				return "", err
			}
			state.Set("watchdog", observation)
			latest = state
		}
		if json {
			encoded, err := p.Stringify(state, 2)
			if err != nil {
				return "", err
			}
			warning := ""
			if skills.Get("exportSkillCandidatePatchTemplate").Bool {
				warning = "[warn] team status --export-skill-candidate-patch-template is ignored when --json is set.\n"
			}
			return warning + string(encoded) + "\n", nil
		}
		options := p.Obj(p.Field("preset", p.Str(preset)))
		if watch {
			meta := WatchMeta(state, p.Obj(
				p.Field("renderIntervalMs", p.Num(interval)),
				p.Field("renderIntervalLabel", cadence.Get("renderIntervalLabel")),
				p.Field("dataRefreshMs", p.Num(refreshMS)),
				p.Field("dataRefreshLabel", p.Str(dataLabel)),
				p.Field("fast", p.Bool(minimal)),
				p.Field("nowMs", p.Num(float64(now().UnixMilli()))),
			), now())
			stalled := tracker.Observe(state, float64(now().UnixMilli()))
			for _, key := range stalled.Keys() {
				meta.Set(key, stalled.Get(key))
			}
			options.Set("watchMeta", meta)
		}
		hudText := strings.TrimRightFunc(hud.Render(state, options), unicode.IsSpace)
		candidateText := ""
		if skills.Get("showSkillCandidates").Bool {
			detail := p.Clone(skills)
			detail.Set("limit", skills.Get("skillCandidateLimit"))
			detail.Set("standalone", p.Bool(skills.Get("skillCandidateView").Text == "detail"))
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
			blocks = append(blocks, "Watchdog: decision="+observation.Get("decision").String()+readiness+" reason="+observation.Get("reason").String())
		}
		if !watch && c.DeathNotices != nil {
			line, err := c.DeathNotices(renderContext, text(p.First(state.Get("selection").Get("sessionId"), p.Str(session))))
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
	exit, err := c.Loop.Watch(ctx, render, p.Obj(p.Field("intervalMs", p.Num(interval)), p.Field("adaptiveInterval", cadence.Get("adaptiveInterval"))))
	if err != nil {
		return Result{}, err
	}
	return Result{ExitCode: exit, Result: latest, Output: prefix}, nil
}
