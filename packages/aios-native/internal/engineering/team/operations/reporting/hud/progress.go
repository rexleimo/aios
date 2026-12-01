package hud

import (
	"math"
	"sort"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

func counts() j.Value {
	return j.Obj(j.Field("total", j.Num(0)), j.Field("queued", j.Num(0)), j.Field("running", j.Num(0)), j.Field("blocked", j.Num(0)), j.Field("done", j.Num(0)))
}
func progressStatus(raw j.Value) string {
	switch text16.RootLower(text(raw)) {
	case "blocked", "needs-input":
		return "blocked"
	case "running":
		return "running"
	case "completed", "simulated", "done":
		return "done"
	}
	return "queued"
}
func increment(out *j.Value, key string) {
	out.Set("total", j.Num(out.Get("total").Num+1))
	out.Set(key, j.Num(out.Get(key).Num+1))
}
func ratio(out *j.Value) {
	value := 0.0
	if total := out.Get("total").Num; total > 0 {
		value = math.Floor(out.Get("done").Num/total*1000+0.5) / 1000
	}
	out.Set("completionRatio", j.Num(value))
}

func Progress(run, plan j.Value) j.Value {
	jobs, turns := items(run.Get("jobRuns")), items(plan.Get("jobs"))
	if len(jobs) == 0 && len(turns) == 0 {
		return j.Value{Kind: j.Null}
	}
	planTypes := map[string]string{}
	for _, turn := range turns {
		if id := text(turn.Get("jobId")); id != "" {
			planTypes[id] = text(turn.Get("launchSpec").Get("executor"))
		}
	}
	totals := counts()
	tools := map[string]j.Value{}
	order := []string{}
	add := func(kind, status string) {
		increment(&totals, status)
		row, exists := tools[kind]
		if !exists {
			row = counts()
			order = append(order, kind)
		}
		increment(&row, status)
		tools[kind] = row
	}
	if len(jobs) == 0 {
		for _, turn := range turns {
			kind := text(turn.Get("launchSpec").Get("executor"))
			if kind == "" {
				kind = "unknown"
			}
			add(kind, progressStatus(turn.Get("status")))
		}
	} else {
		for _, job := range jobs {
			kind := text(job.Get("executor"))
			if kind == "" {
				kind = planTypes[text(job.Get("jobId"))]
			}
			if kind == "" {
				registry := []string{}
				for _, entry := range items(run.Get("executorRegistry")) {
					if value := text(entry); value != "" {
						registry = append(registry, value)
					}
				}
				if len(registry) == 1 {
					kind = registry[0]
				}
			}
			if kind == "" {
				kind = "unknown"
			}
			add(kind, progressStatus(job.Get("status")))
		}
	}
	ratio(&totals)
	comparator := collate.New(language.AmericanEnglish)
	sort.SliceStable(order, func(a, b int) bool {
		left, right := tools[order[a]], tools[order[b]]
		for _, key := range []string{"blocked", "running", "total"} {
			if l, r := left.Get(key).Num, right.Get(key).Num; l != r {
				return l > r
			}
		}
		return comparator.CompareString(order[a], order[b]) < 0
	})
	rows := []j.Value{}
	for _, kind := range order {
		row := j.Obj(j.Field("tool", j.Str(kind)))
		value := tools[kind]
		for _, key := range value.Keys() {
			row.Set(key, value.Get(key))
		}
		ratio(&row)
		rows = append(rows, row)
	}
	return j.Obj(j.Field("jobs", totals), j.Field("tools", j.Arr(rows...)))
}
