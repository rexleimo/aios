package history

import (
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func Record(meta, state p.Value) p.Value {
	updated := text(meta.Get("updatedAt"))
	if updated == "" {
		updated = text(meta.Get("createdAt"))
	}
	dispatch := p.Null()
	if value := state.Get("latestDispatch"); value.Truthy() {
		dispatch = p.Obj(
			p.Field("ok", p.Bool(strictTrue(value.Get("ok")))),
			p.Field("jobCount", p.Num(count(value.Get("jobCount")))),
			p.Field("blockedJobs", p.Num(count(value.Get("blockedJobs")))),
			p.Field("artifactPath", p.Str(text(value.Get("artifactPath")))),
		)
	}
	hindsight := p.Null()
	if value := state.Get("dispatchHindsight"); object(value) {
		hindsight = p.Obj()
		for _, key := range []string{"pairsAnalyzed", "comparedJobs", "resolvedBlockedTurns", "repeatedBlockedTurns", "regressions"} {
			hindsight.Set(key, p.Num(count(value.Get(key))))
		}
		failure, job := p.Value{}, p.Value{}
		if rows := array(value.Get("topRepeatedFailureClasses")); len(rows) > 0 {
			failure = rows[0].Get("failureClass")
		}
		if rows := array(value.Get("topRepeatedJobs")); len(rows) > 0 {
			job = rows[0].Get("jobId")
		}
		hindsight.Set("topFailureClass", nullable(failure))
		hindsight.Set("topRepeatedJobId", nullable(job))
	}
	project := func(value p.Value, fields []string) p.Value {
		if !object(value) {
			return p.Null()
		}
		out := p.Obj()
		for _, key := range fields {
			if key == "lessonCount" {
				out.Set(key, p.Num(count(value.Get(key))))
			} else {
				out.Set(key, nullable(value.Get(key)))
			}
		}
		return out
	}
	return p.Obj(
		p.Field("sessionId", p.Str(text(meta.Get("sessionId")))),
		p.Field("updatedAt", p.Str(updated)),
		p.Field("status", p.Str(text(meta.Get("status")))),
		p.Field("goal", p.Str(text(meta.Get("goal")))),
		p.Field("dispatchInsights", Insights(state.Get("latestDispatch").Get("dispatchInsights"))),
		p.Field("dispatch", dispatch),
		p.Field("dispatchHindsight", hindsight),
		p.Field("qualityGate", project(state.Get("latestQualityGate"), []string{"outcome", "categoryRef", "failureCategory"})),
		p.Field("dispatchFixHint", project(state.Get("dispatchFixHint"), []string{"targetId", "evidence", "nextCommand", "nextArtifact"})),
		p.Field("skillCandidate", project(state.Get("latestSkillCandidate"), []string{"skillId", "scope", "failureClass", "lessonKind", "lessonCount", "reviewMode", "reviewStatus", "sourceDraftTargetId", "artifactPath"})),
	)
}

func Render(report p.Value) (string, error) {
	labels := []string{}
	if report.Get("qualityFailedOnly").Bool {
		labels = append(labels, "quality-gate failed only")
	}
	if text(report.Get("qualityCategory")) != "" {
		labels = append(labels, "quality-category="+text(report.Get("qualityCategory")))
	}
	if prefixes := array(report.Get("qualityCategoryPrefixes")); len(prefixes) > 0 {
		parts := []string{}
		for _, prefix := range prefixes {
			parts = append(parts, prefix.Text)
		}
		labels = append(labels, "quality-category-prefix="+strings.Join(parts, ","), "quality-category-prefix-mode="+text(report.Get("qualityCategoryPrefixMode")))
	}
	if draft := text(report.Get("draftId")); draft != "" {
		labels = append(labels, "draft-id="+draft)
	}
	lines := []string{"AIOS Team History (provider=" + text(report.Get("provider")) + " agent=" + text(report.Get("agent")) + ")", ""}
	if len(labels) > 0 {
		lines[1] = "Filter: " + strings.Join(labels, "; ")
	}
	summary := report.Get("summary")
	parts := []string{"Summary: sessions=" + number(summary.Get("total")), "dispatchBlocked=" + number(summary.Get("dispatchBlocked")), "hindsightUnstable=" + number(summary.Get("hindsightUnstable"))}
	for _, field := range []struct{ key, id string }{{"topFailures", "failureClass"}, {"topQualityFailures", "failureCategory"}, {"topFixHints", "targetId"}, {"topJobs", "jobId"}, {"topSkillCandidates", "skillId"}, {"topInsightSignals", "signalId"}} {
		rows := []string{}
		for _, row := range array(summary.Get(field.key)) {
			id := text(row.Get(field.id))
			if field.key == "topSkillCandidates" {
				suffix := text(row.Get("failureClass"))
				if suffix == "" {
					suffix = text(row.Get("scope"))
				}
				if suffix != "" {
					id += "/" + suffix
				}
			}
			rows = append(rows, id+"="+number(row.Get("count")))
		}
		value := "none"
		if len(rows) > 0 {
			value = strings.Join(rows, ", ")
		}
		parts = append(parts, field.key+"="+value)
	}
	lines = append(lines, strings.Join(parts, " "))
	records := array(report.Get("records"))
	if len(records) == 0 {
		lines = append(lines, "- (none)")
	}
	for _, record := range records {
		line, err := Line(record)
		if err != nil {
			return "", err
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n") + "\n\n", nil
}
