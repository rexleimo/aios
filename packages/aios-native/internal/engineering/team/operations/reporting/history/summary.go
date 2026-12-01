package history

import (
	"sort"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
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
func (c counter) top(field string) j.Value {
	keys := append([]string{}, c.keys...)
	comparator := collate.New(language.AmericanEnglish)
	sort.SliceStable(keys, func(a, b int) bool {
		if c.values[keys[a]] != c.values[keys[b]] {
			return c.values[keys[a]] > c.values[keys[b]]
		}
		return comparator.CompareString(keys[a], keys[b]) < 0
	})
	rows := []j.Value{}
	for _, key := range keys[:min(5, len(keys))] {
		rows = append(rows, j.Obj(j.Field(field, j.Str(key)), j.Field("count", j.Num(float64(c.values[key])))))
	}
	return j.Arr(rows...)
}

func Summary(value j.Value) j.Value {
	records := array(value)
	blocked, unstable := 0, 0
	failures, qualityFailures, fixes, jobs, signals := counter{}, counter{}, counter{}, counter{}, counter{}
	skillKeys := []string{}
	skillRows := map[string]j.Value{}
	skillCounts := map[string]int{}
	for _, record := range records {
		if dispatch := record.Get("dispatch"); object(dispatch) {
			if ok := dispatch.Get("ok"); ok.Kind == j.Boolean && !ok.Bool {
				blocked++
			}
		}
		hindsight := record.Get("dispatchHindsight")
		if !object(hindsight) {
			hindsight = j.Value{}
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
					skillRows[key] = j.Obj(j.Field("skillId", j.Str(skill)), j.Field("failureClass", nullable(j.Str(failure))), j.Field("scope", nullable(j.Str(scope))), j.Field("count", j.Num(0)))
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
		return comparator.CompareString(j.First(l.Get("failureClass"), l.Get("scope"), j.Str("")).JSString(), j.First(r.Get("failureClass"), r.Get("scope"), j.Str("")).JSString()) < 0
	})
	skills := []j.Value{}
	for _, key := range skillKeys[:min(5, len(skillKeys))] {
		row := skillRows[key]
		row.Set("count", j.Num(float64(skillCounts[key])))
		skills = append(skills, row)
	}
	return j.Obj(j.Field("total", j.Num(float64(len(records)))), j.Field("dispatchBlocked", j.Num(float64(blocked))), j.Field("hindsightUnstable", j.Num(float64(unstable))), j.Field("topFailures", failures.top("failureClass")), j.Field("topQualityFailures", qualityFailures.top("failureCategory")), j.Field("topFixHints", fixes.top("targetId")), j.Field("topJobs", jobs.top("jobId")), j.Field("topSkillCandidates", j.Arr(skills...)), j.Field("topInsightSignals", signals.top("signalId")))
}
