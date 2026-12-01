package application

import (
	"encoding/json"
	"errors"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"math"
	"strconv"
	"strings"
)

func workInteger(value j.Value, fallback float64) float64 {
	if value.Nullish() {
		return fallback
	}
	text := text16.TrimSpace(value.JSString())
	end := 0
	if len(text) > 0 && (text[0] == '+' || text[0] == '-') {
		end++
	}
	start := end
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	if end == start {
		return fallback
	}
	number, err := strconv.ParseFloat(text[:end], 64)
	if err != nil || math.IsInf(number, 0) || math.IsNaN(number) || number <= 0 {
		return fallback
	}
	return number
}

// 中文注释：保留 JS 导出的原始值转换、严格 true 和字段闭集。parseInt
// 读取十进制前缀，不能用 Go 的整串 Atoi 或把大数提前缩成机器 int。
func NormalizeWorkValue(raw, env j.Value) (j.Value, error) {
	text := func(key string) string { return text16.TrimSpace(j.First(raw.Get(key), j.Str("")).JSString()) }
	flag := func(key string) bool { v := raw.Get(key); return v.Kind == j.Boolean && v.Bool }
	task, resume, session := text("taskTitle"), text("resumeSessionId"), text("sessionId")
	if task == "" && resume == "" {
		return j.Value{}, errors.New("work requires --task <title> (or --resume <session-id>)")
	}
	blueprint := strings.ToLower(text16.TrimSpace(j.First(raw.Get("blueprint"), j.Str("feature")).JSString()))
	switch blueprint {
	case "feature", "bugfix", "refactor", "security":
	default:
		return j.Value{}, errors.New("orchestrate blueprint must be one of: feature, bugfix, refactor, security")
	}
	fallback := "text"
	if flag("json") {
		fallback = "json"
	}
	format := strings.ToLower(text16.TrimSpace(j.First(raw.Get("format"), j.Str(fallback)).JSString()))
	if format != "text" && format != "json" {
		return j.Value{}, errors.New("--format must be one of: text, json")
	}
	concurrency := workInteger(raw.Get("concurrency"), 3)
	if flag("serial") {
		concurrency = 1
	}
	mode := "live"
	if flag("dryRun") {
		mode = "dry-run"
	}
	preflight := "none"
	if session != "" {
		preflight = "auto"
	}
	client := text16.TrimSpace(j.First(raw.Get("clientId"), env.Get("AIOS_SUBAGENT_CLIENT"), j.Str("codex-cli")).JSString())
	return j.Obj(j.Field("taskTitle", j.Str(task)), j.Field("contextSummary", j.Str(text("contextSummary"))), j.Field("clientId", j.Str(client)), j.Field("concurrency", j.Num(concurrency)), j.Field("serial", j.Bool(flag("serial"))), j.Field("dryRun", j.Bool(flag("dryRun"))), j.Field("executionMode", j.Str(mode)), j.Field("dispatchMode", j.Str("local")), j.Field("blueprint", j.Str(blueprint)), j.Field("planPath", j.Str(text("planPath"))), j.Field("sessionId", j.Str(session)), j.Field("resumeSessionId", j.Str(resume)), j.Field("retryBlocked", j.Bool(flag("retryBlocked"))), j.Field("force", j.Bool(flag("force"))), j.Field("preflightMode", j.Str(preflight)), j.Field("format", j.Str(format)), j.Field("limit", j.Num(workInteger(raw.Get("limit"), 10)))), nil
}
func NormalizeWork(o Options, env map[string]string) (Options, error) {
	encoded, err := json.Marshal(o)
	if err != nil {
		return o, err
	}
	raw, err := j.Parse(encoded)
	if err != nil {
		return o, err
	}
	environment := j.Obj(j.Field("AIOS_SUBAGENT_CLIENT", j.Str(env["AIOS_SUBAGENT_CLIENT"])))
	v, err := NormalizeWorkValue(raw, environment)
	if err != nil {
		return o, err
	}
	o.Task = v.Get("taskTitle").Text
	o.Context = v.Get("contextSummary").Text
	o.Client = v.Get("clientId").Text
	o.PlanPath = v.Get("planPath").Text
	o.Session = v.Get("sessionId").Text
	o.Resume = v.Get("resumeSessionId").Text
	o.Mode = v.Get("executionMode").Text
	o.Dispatch = "local"
	o.Blueprint = v.Get("blueprint").Text
	o.Preflight = v.Get("preflightMode").Text
	o.Format = v.Get("format").Text
	bounded := func(value float64) int {
		maximum := int(^uint(0) >> 1)
		if value >= float64(maximum) {
			return maximum
		}
		return int(value)
	}
	o.Concurrency = bounded(v.Get("concurrency").Num)
	o.Limit = bounded(v.Get("limit").Num)
	return o, nil
}

// normalize retains orchestrate defaults and cross-option errors. Work has its
// own public normalization contract above, then supplies explicit mode/settings.
func normalize(o Options) (Options, error) {
	o.Blueprint = text16.TrimSpace(o.Blueprint)
	o.BlueprintExplicit = o.Blueprint != ""
	if o.Blueprint == "" {
		o.Blueprint = "feature"
	}
	o.Blueprint = strings.ToLower(o.Blueprint)
	switch o.Blueprint {
	case "feature", "bugfix", "refactor", "security":
	default:
		return o, errors.New("orchestrate blueprint must be one of: feature, bugfix, refactor, security")
	}
	o.Task = text16.TrimSpace(o.Task)
	o.TaskExplicit = o.Task != ""
	if o.Task == "" {
		o.Task = "Untitled task"
	}
	o.Context, o.PlanPath, o.ContextTask = text16.TrimSpace(o.Context), text16.TrimSpace(o.PlanPath), text16.TrimSpace(o.ContextTask)
	o.Session, o.Resume = text16.TrimSpace(o.Session), text16.TrimSpace(o.Resume)
	if o.Session == "" {
		o.Session = o.Resume
	}
	if o.Resume == "" {
		o.Resume = o.Session
	}
	o.Recommendation = text16.TrimSpace(o.Recommendation)
	dispatchProvided, modeProvided := text16.TrimSpace(o.Dispatch) != "", text16.TrimSpace(o.Mode) != ""
	o.Dispatch, o.Mode, o.Preflight = strings.ToLower(text16.TrimSpace(o.Dispatch)), strings.ToLower(text16.TrimSpace(o.Mode)), strings.ToLower(text16.TrimSpace(o.Preflight))
	if o.Dispatch == "" {
		o.Dispatch = "none"
	}
	if o.Mode == "" {
		o.Mode = "none"
	}
	if o.Preflight == "" {
		o.Preflight = "none"
	}
	if o.Dispatch != "none" && o.Dispatch != "local" {
		return o, errors.New("--dispatch must be one of: none, local")
	}
	if o.Mode != "none" && o.Mode != "live" && o.Mode != "dry-run" {
		return o, errors.New("--execute must be one of: none, dry-run, live")
	}
	if o.Preflight != "none" && o.Preflight != "auto" {
		return o, errors.New("--preflight must be one of: none, auto")
	}
	if !dispatchProvided && !modeProvided {
		o.Dispatch, o.Mode = "local", "dry-run"
	}
	if !dispatchProvided && modeProvided && o.Mode != "none" {
		o.Dispatch = "local"
	}
	if o.Dispatch == "local" && !modeProvided {
		o.Mode = "dry-run"
	}
	if o.Recommendation != "" && o.Session == "" {
		return o, errors.New("--recommendation requires --session")
	}
	if o.Mode != "none" && o.Dispatch != "local" {
		return o, errors.New("--execute requires --dispatch local")
	}
	if o.Preflight != "none" && o.Session == "" {
		return o, errors.New("--preflight requires --session")
	}
	if o.Retry && o.Resume == "" {
		return o, errors.New("--retry-blocked requires --resume <session-id> or --session <session-id>")
	}
	if o.Format == "" {
		o.Format = "text"
		if o.JSON {
			o.Format = "json"
		}
	}
	o.Format = strings.ToLower(text16.TrimSpace(o.Format))
	if o.Format != "json" && o.Format != "text" {
		return o, errors.New("--format must be one of: text, json")
	}
	if o.Concurrency <= 0 {
		o.Concurrency = 3
	}
	if o.Limit <= 0 {
		o.Limit = 10
	}
	if o.ContextBudget <= 0 {
		o.ContextBudget = 12000
	}
	return o, nil
}
