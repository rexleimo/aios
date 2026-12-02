package status

import (
	"math"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type StallTracker struct {
	Threshold float64
	signature string
	changedAt float64
	hasTime   bool
}

func StalledThreshold(raw p.Value) float64 {
	value := operations.DecimalPrefix(text(raw))
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
		value = 30000
	}
	return math.Min(600000, math.Max(1000, math.Floor(value)))
}

func stallCounts(value p.Value) p.Value {
	if !object(value) || count(value.Get("total")) <= 0 {
		return p.Null()
	}
	out := p.Obj()
	for _, key := range []string{"total", "done", "running", "blocked", "queued"} {
		out.Set(key, p.Num(count(value.Get(key))))
	}
	return out
}

func (t *StallTracker) Observe(state p.Value, now float64) p.Value {
	threshold := StalledThreshold(p.Num(t.Threshold))
	dispatch := state.Get("latestDispatch")
	counts := stallCounts(dispatch.Get("jobProgress"))
	signature := ""
	tools := []p.Value{}
	if object(dispatch) && !counts.Nullish() {
		for _, value := range array(dispatch.Get("toolProgress")) {
			if tool := text(value.Get("tool")); tool != "" {
				if normalized := stallCounts(value); !normalized.Nullish() {
					row := p.Obj(p.Field("tool", p.Str(tool)))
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
		raw, _ := p.Stringify(p.Obj(
			p.Field("ok", p.Bool(truth(dispatch.Get("ok")))),
			p.Field("mode", p.Str(text(dispatch.Get("mode")))),
			p.Field("jobCounts", counts),
			p.Field("tools", p.Arr(tools...)),
		), 0)
		signature = string(raw)
	}
	if signature == "" || counts.Get("done").Num >= counts.Get("total").Num {
		t.signature, t.changedAt, t.hasTime = signature, now, true
		return p.Null()
	}
	if t.signature == "" || signature != t.signature || !t.hasTime {
		t.signature, t.changedAt, t.hasTime = signature, now, true
		return p.Null()
	}
	stalled := math.Max(0, now-t.changedAt)
	if stalled < threshold {
		return p.Null()
	}
	labels := []string{}
	for _, tool := range tools[:min(2, len(tools))] {
		labels = append(labels, tool.Get("tool").Text+":"+p.Num(tool.Get("done").Num).String()+"/"+p.Num(tool.Get("total").Num).String()+"(r="+p.Num(tool.Get("running").Num).String()+" b="+p.Num(tool.Get("blocked").Num).String()+" q="+p.Num(tool.Get("queued").Num).String()+")")
	}
	if len(tools) > 2 {
		labels = append(labels, "+"+p.Num(float64(len(tools)-2)).String())
	}
	return p.Obj(
		p.Field("stalled", p.Bool(true)),
		p.Field("stalledForMs", p.Num(stalled)),
		p.Field("stalledThresholdMs", p.Num(threshold)),
		p.Field("stalledJobCounts", counts),
		p.Field("stalledToolSummary", p.Str(strings.Join(labels, " | "))),
	)
}
