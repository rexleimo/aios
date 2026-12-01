package history

import (
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func Record(meta, state j.Value) j.Value {
	updated := text(meta.Get("updatedAt"))
	if updated == "" {
		updated = text(meta.Get("createdAt"))
	}
	dispatch := j.Value{Kind: j.Null}
	if value := state.Get("latestDispatch"); value.Truthy() {
		dispatch = j.Obj(j.Field("ok", j.Bool(strictTrue(value.Get("ok")))), j.Field("jobCount", j.Num(count(value.Get("jobCount")))), j.Field("blockedJobs", j.Num(count(value.Get("blockedJobs")))), j.Field("artifactPath", j.Str(text(value.Get("artifactPath")))))
	}
	hindsight := j.Value{Kind: j.Null}
	if value := state.Get("dispatchHindsight"); object(value) {
		hindsight = j.Obj()
		for _, key := range []string{"pairsAnalyzed", "comparedJobs", "resolvedBlockedTurns", "repeatedBlockedTurns", "regressions"} {
			hindsight.Set(key, j.Num(count(value.Get(key))))
		}
		failure, job := j.Value{}, j.Value{}
		if rows := array(value.Get("topRepeatedFailureClasses")); len(rows) > 0 {
			failure = rows[0].Get("failureClass")
		}
		if rows := array(value.Get("topRepeatedJobs")); len(rows) > 0 {
			job = rows[0].Get("jobId")
		}
		hindsight.Set("topFailureClass", nullable(failure))
		hindsight.Set("topRepeatedJobId", nullable(job))
	}
	project := func(value j.Value, fields []string) j.Value {
		if !object(value) {
			return j.Value{Kind: j.Null}
		}
		out := j.Obj()
		for _, key := range fields {
			if key == "lessonCount" {
				out.Set(key, j.Num(count(value.Get(key))))
			} else {
				out.Set(key, nullable(value.Get(key)))
			}
		}
		return out
	}
	return j.Obj(j.Field("sessionId", j.Str(text(meta.Get("sessionId")))), j.Field("updatedAt", j.Str(updated)), j.Field("status", j.Str(text(meta.Get("status")))), j.Field("goal", j.Str(text(meta.Get("goal")))), j.Field("dispatchInsights", Insights(state.Get("latestDispatch").Get("dispatchInsights"))), j.Field("dispatch", dispatch), j.Field("dispatchHindsight", hindsight), j.Field("qualityGate", project(state.Get("latestQualityGate"), []string{"outcome", "categoryRef", "failureCategory"})), j.Field("dispatchFixHint", project(state.Get("dispatchFixHint"), []string{"targetId", "evidence", "nextCommand", "nextArtifact"})), j.Field("skillCandidate", project(state.Get("latestSkillCandidate"), []string{"skillId", "scope", "failureClass", "lessonKind", "lessonCount", "reviewMode", "reviewStatus", "sourceDraftTargetId", "artifactPath"})))
}

func Render(report j.Value) (string, error) {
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
