package history

import (
	"sort"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type counter struct {
	keys   []string
	values map[string]int
}

func (c *counter) add(key string) {
	if c.values == nil {
		c.values = map[string]int{}
	}
	if _, ok := c.values[key]; !ok {
		c.keys = append(c.keys, key)
	}
	c.values[key]++
}

func (c counter) top(field string) p.Value {
	keys := append([]string{}, c.keys...)
	comparator := collate.New(language.AmericanEnglish)
	sort.SliceStable(keys, func(a, b int) bool {
		if c.values[keys[a]] != c.values[keys[b]] {
			return c.values[keys[a]] > c.values[keys[b]]
		}
		return comparator.CompareString(keys[a], keys[b]) < 0
	})
	rows := []p.Value{}
	for _, key := range keys[:min(5, len(keys))] {
		rows = append(rows, p.Obj(p.Field(field, p.Str(key)), p.Field("count", p.Num(float64(c.values[key])))))
	}
	return p.Arr(rows...)
}

func Summary(value p.Value) p.Value {
	records := array(value)
	blocked, unstable := 0, 0
	failures, qualityFailures, fixes, jobs, signals := counter{}, counter{}, counter{}, counter{}, counter{}
	skillKeys := []string{}
	skillRows := map[string]p.Value{}
	skillCounts := map[string]int{}
	for _, record := range records {
		if dispatch := record.Get("dispatch"); object(dispatch) {
			if ok := dispatch.Get("ok"); ok.Kind == p.BoolKind && !ok.Bool {
				blocked++
			}
		}
		hindsight := record.Get("dispatchHindsight")
		if !object(hindsight) {
			hindsight = p.Value{}
		}
		if count(hindsight.Get("pairsAnalyzed")) > 0 && (count(hindsight.Get("repeatedBlockedTurns")) > 0 || count(hindsight.Get("regressions")) > 0) {
			unstable++
		}
		if failure := text(hindsight.Get("topFailureClass")); failure != "" {
			failures.add(failure)
		}
		if job := text(hindsight.Get("topRepeatedJobId")); job != "" {
			jobs.add(job)
		}
		if fix := record.Get("dispatchFixHint"); object(fix) {
			if key := text(fix.Get("targetId")); key != "" {
				fixes.add(key)
			}
		}
		if candidate := record.Get("skillCandidate"); object(candidate) {
			if skill := text(candidate.Get("skillId")); skill != "" {
				failure, scope := text(candidate.Get("failureClass")), text(candidate.Get("scope"))
				suffix := failure
				if suffix == "" {
					suffix = scope
				}
				key := skill + "::" + suffix
				if _, exists := skillRows[key]; !exists {
					skillKeys = append(skillKeys, key)
					skillRows[key] = p.Obj(
						p.Field("skillId", p.Str(skill)),
						p.Field("failureClass", nullable(p.Str(failure))),
						p.Field("scope", nullable(p.Str(scope))),
						p.Field("count", p.Num(0)),
					)
				}
				skillCounts[key]++
			}
		}
		if insights := record.Get("dispatchInsights"); object(insights) {
			if signal := text(insights.Get("topSignalId")); signal != "" {
				signals.add(signal)
			}
		}
		if gate := record.Get("qualityGate"); object(gate) && quality(gate.Get("outcome")) == "failed" {
			if category := text(gate.Get("failureCategory")); category != "" {
				qualityFailures.add(category)
			}
		}
	}
	comparator := collate.New(language.AmericanEnglish)
	sort.SliceStable(skillKeys, func(a, b int) bool {
		left, right := skillKeys[a], skillKeys[b]
		if skillCounts[left] != skillCounts[right] {
			return skillCounts[left] > skillCounts[right]
		}
		l, r := skillRows[left], skillRows[right]
		if order := comparator.CompareString(text(l.Get("skillId")), text(r.Get("skillId"))); order != 0 {
			return order < 0
		}
		return comparator.CompareString(p.First(l.Get("failureClass"), l.Get("scope"), p.Str("")).String(), p.First(r.Get("failureClass"), r.Get("scope"), p.Str("")).String()) < 0
	})
	skills := []p.Value{}
	for _, key := range skillKeys[:min(5, len(skillKeys))] {
		row := skillRows[key]
		row.Set("count", p.Num(float64(skillCounts[key])))
		skills = append(skills, row)
	}
	return p.Obj(
		p.Field("total", p.Num(float64(len(records)))),
		p.Field("dispatchBlocked", p.Num(float64(blocked))),
		p.Field("hindsightUnstable", p.Num(float64(unstable))),
		p.Field("topFailures", failures.top("failureClass")),
		p.Field("topQualityFailures", qualityFailures.top("failureCategory")),
		p.Field("topFixHints", fixes.top("targetId")),
		p.Field("topJobs", jobs.top("jobId")),
		p.Field("topSkillCandidates", p.Arr(skills...)),
		p.Field("topInsightSignals", signals.top("signalId")),
	)
}
