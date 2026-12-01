package status

import (
	"math"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type StallTracker struct {
	Threshold float64
	signature string
	changedAt float64
	hasTime   bool
}

func StalledThreshold(raw j.Value) float64 {
	value := operations.DecimalPrefix(text(raw))
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
		value = 30000
	}
	return math.Min(600000, math.Max(1000, math.Floor(value)))
}
func stallCounts(value j.Value) j.Value {
	if !object(value) || count(value.Get("total")) <= 0 {
		return j.Value{Kind: j.Null}
	}
	out := j.Obj()
	for _, key := range []string{"total", "done", "running", "blocked", "queued"} {
		out.Set(key, j.Num(count(value.Get(key))))
	}
	return out
}
func (t *StallTracker) Observe(state j.Value, now float64) j.Value {
	threshold := StalledThreshold(j.Num(t.Threshold))
	dispatch := state.Get("latestDispatch")
	counts := stallCounts(dispatch.Get("jobProgress"))
	signature := ""
	tools := []j.Value{}
	if object(dispatch) && !counts.Nullish() {
		for _, value := range array(dispatch.Get("toolProgress")) {
			if tool := text(value.Get("tool")); tool != "" {
				if normalized := stallCounts(value); !normalized.Nullish() {
					row := j.Obj(j.Field("tool", j.Str(tool)))
					for _, key := range normalized.Keys() {
						row.Set(key, normalized.Get(key))
					}
					tools = append(tools, row)
				}
			}
		}
		comparator := collate.New(language.AmericanEnglish)
		sort.SliceStable(tools, func(a, b int) bool {
			for _, key := range []string{"blocked", "running", "total"} {
				if l, r := tools[a].Get(key).Num, tools[b].Get(key).Num; l != r {
					return l > r
				}
			}
			return comparator.CompareString(tools[a].Get("tool").Text, tools[b].Get("tool").Text) < 0
		})
		raw, _ := j.Stringify(j.Obj(j.Field("ok", j.Bool(truth(dispatch.Get("ok")))), j.Field("mode", j.Str(text(dispatch.Get("mode")))), j.Field("jobCounts", counts), j.Field("tools", j.Arr(tools...))), 0)
		signature = string(raw)
	}
	if signature == "" || counts.Get("done").Num >= counts.Get("total").Num {
		t.signature, t.changedAt, t.hasTime = signature, now, true
		return j.Value{Kind: j.Null}
	}
	if t.signature == "" || signature != t.signature || !t.hasTime {
		t.signature, t.changedAt, t.hasTime = signature, now, true
		return j.Value{Kind: j.Null}
	}
	stalled := math.Max(0, now-t.changedAt)
	if stalled < threshold {
		return j.Value{Kind: j.Null}
	}
	labels := []string{}
	for _, tool := range tools[:min(2, len(tools))] {
		labels = append(labels, tool.Get("tool").Text+":"+j.Num(tool.Get("done").Num).JSString()+"/"+j.Num(tool.Get("total").Num).JSString()+"(r="+j.Num(tool.Get("running").Num).JSString()+" b="+j.Num(tool.Get("blocked").Num).JSString()+" q="+j.Num(tool.Get("queued").Num).JSString()+")")
	}
	if len(tools) > 2 {
		labels = append(labels, "+"+j.Num(float64(len(tools)-2)).JSString())
	}
	return j.Obj(j.Field("stalled", j.Bool(true)), j.Field("stalledForMs", j.Num(stalled)), j.Field("stalledThresholdMs", j.Num(threshold)), j.Field("stalledJobCounts", counts), j.Field("stalledToolSummary", j.Str(strings.Join(labels, " | "))))
}
