package learning

import (
	"context"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"sort"
	"strings"
	"time"
)

// Hindsight projects an explicit ordered artifact observation set. HUD and
// preparation share analysis; callers retain canonical path and registry ownership.
func Hindsight(ctx context.Context, meta p.Value, references []p.Value, artifacts map[string]p.Value, registry Registry, now time.Time) (p.Value, error) {
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	provider, team, err := registry.FromRuntime(ctx, strings.ToLower(s(first(meta.Get("agent"), meta.Get("session").Get("agent")))))
	if err != nil {
		return p.Value{}, err
	}
	rows := []evidence{}
	for _, ref := range references {
		rows = append(rows, evidence{record: ref, artifact: artifacts[s(ref.Get("artifactPath"))]})
	}
	return buildHindsight(meta, rows, provider, team, now)
}

type dispatchRecord struct {
	path, persisted, mode string
	ok                    bool
	turns                 []p.Value
	order                 []string
	byID                  map[string]p.Value
}
type transition struct {
	kind     string
	from, to p.Value
}
type pair struct {
	from, to    string
	compared    int
	transitions []transition
}

func extractRecord(path string, artifact p.Value) dispatchRecord {
	telemetry := map[string]p.Value{}
	for _, item := range artifact.Get("workItemTelemetry").Get("items").Items {
		if id := s(item.Get("itemId")); id != "" {
			telemetry[id] = item
		}
	}
	run := artifact.Get("dispatchRun")
	record := dispatchRecord{path: s(p.Str(path)), persisted: s(artifact.Get("persistedAt")), mode: s(first(run.Get("mode"), run.Get("executionMode"))), ok: truth(run.Get("ok")), turns: []p.Value{}, order: []string{}, byID: map[string]p.Value{}}
	for _, job := range run.Get("jobRuns").Items {
		id := s(job.Get("jobId"))
		if id == "" {
			continue
		}
		item := telemetry[id]
		failure := s(item.Get("failureClass"))
		if failure == "" {
			failure = s(job.Get("failureClass"))
		}
		if failure == "" {
			failure = "runtime-error"
		}
		retry := s(item.Get("retryClass"))
		if retry == "" {
			retry = s(job.Get("retryClass"))
		}
		if retry == "" {
			retry = "none"
		}
		role, kind, state := s(job.Get("role")), s(job.Get("jobType")), s(job.Get("status"))
		if role == "" {
			role = "unknown"
		}
		if kind == "" {
			kind = "unknown"
		}
		if state == "" {
			state = "queued"
		}
		row := object("jobId", id, "jobType", kind, "role", role, "status", state, "normalizedStatus", status(job.Get("status")), "turnId", s(job.Get("turnId")), "workItemRefs", unique(job.Get("workItemRefs")), "attempts", count(job.Get("attempts")), "failureClass", failure, "retryClass", retry, "error", clip(first(job.Get("output").Get("error"), job.Get("output").Get("rawOutput"), p.Str("")).String(), 300))
		record.turns = append(record.turns, row)
		if _, ok := record.byID[id]; !ok {
			record.order = append(record.order, id)
		}
		record.byID[id] = row
	}
	return record
}

func buildHindsight(meta p.Value, evidenceRows []evidence, provider string, teamProvider bool, now time.Time) (p.Value, error) {
	session := s(first(meta.Get("sessionId"), meta.Get("session").Get("sessionId")))
	references := []p.Value{}
	selected := []evidence{}
	seen := map[string]bool{}
	for _, entry := range evidenceRows {
		path := s(entry.record.Get("artifactPath"))
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		references = append(references, object("artifactPath", path, "ts", s(entry.record.Get("ts"))))
		selected = append(selected, entry)
		if len(selected) >= 6 {
			break
		}
	}
	var sessionValue, providerValue any
	if session != "" {
		sessionValue = session
	}
	if provider != "" {
		providerValue = provider
	}
	out := object("schemaVersion", 1, "generatedAt", iso(now), "sessionId", sessionValue, "provider", providerValue, "artifacts", references, "pairsAnalyzed", 0, "comparedJobs", 0, "resolvedBlockedTurns", 0, "repeatedBlockedTurns", 0, "regressions", 0, "topRepeatedJobs", list(), "topRepeatedFailureClasses", list(), "lessons", list())
	if len(references) < 2 {
		return out, nil
	}
	loaded := []dispatchRecord{}
	for _, entry := range selected {
		if !entry.artifact.Truthy() {
			continue
		}
		loaded = append(loaded, extractRecord(s(entry.record.Get("artifactPath")), entry.artifact))
	}
	sort.SliceStable(loaded, func(a, b int) bool { return compare(loaded[b].persisted, loaded[a].persisted) < 0 })
	if len(loaded) < 2 {
		return out, nil
	}
	pairs := []pair{}
	repeatedJobs, repeatedFailures := map[string]float64{}, map[string]float64{}
	for n := 0; n < len(loaded)-1 && len(pairs) < 3; n++ {
		older, newer := loaded[n+1], loaded[n]
		pr := pair{from: older.path, to: newer.path, transitions: []transition{}}
		for _, id := range older.order {
			from := older.byID[id]
			to, ok := newer.byID[id]
			if !ok {
				continue
			}
			pr.compared++
			fromState, toState := s(from.Get("normalizedStatus")), s(to.Get("normalizedStatus"))
			kind := ""
			if fromState == "blocked" && toState == "done" {
				kind = "resolved"
			} else if fromState == "blocked" && toState == "blocked" {
				kind = "repeat-blocked"
			} else if fromState == "done" && toState == "blocked" {
				kind = "regression"
			}
			if kind != "" {
				pr.transitions = append(pr.transitions, transition{kind: kind, from: from, to: to})
			}
			if kind == "resolved" {
				increment(&out, "resolvedBlockedTurns", 1)
			}
			if kind == "repeat-blocked" {
				increment(&out, "repeatedBlockedTurns", 1)
				repeatedJobs[id]++
				repeatedFailures[s(from.Get("failureClass"))]++
			}
			if kind == "regression" {
				increment(&out, "regressions", 1)
			}
		}
		increment(&out, "pairsAnalyzed", 1)
		increment(&out, "comparedJobs", float64(pr.compared))
		pairs = append(pairs, pr)
	}
	jobs, failures := sortedCounts(repeatedJobs, "jobId"), sortedCounts(repeatedFailures, "failureClass")
	out.Set("topRepeatedJobs", value(jobs[:min(5, len(jobs))]))
	out.Set("topRepeatedFailureClasses", value(failures[:min(5, len(failures))]))
	artifacts := []p.Value{}
	for _, record := range loaded {
		artifacts = append(artifacts, object("artifactPath", record.path, "persistedAt", record.persisted, "ok", record.ok, "mode", record.mode, "turns", len(record.turns)))
	}
	out.Set("artifacts", value(artifacts))
	lessons := distill(pairs, session, provider, teamProvider)
	out.Set("lessons", value(lessons[:min(12, len(lessons))]))
	return out, nil
}

func distill(pairs []pair, session, provider string, teamProvider bool) []p.Value {
	lessons := []p.Value{}
	for _, pair := range pairs {
		for _, t := range pair.transitions {
			if t.kind != "repeat-blocked" && t.kind != "regression" {
				continue
			}
			refs := t.from.Get("workItemRefs")
			if len(refs.Items) == 0 {
				refs = t.to.Get("workItemRefs")
			}
			part := func(path string, turn p.Value) p.Value {
				return object("artifactPath", path, "turnId", turn.Get("turnId"), "status", turn.Get("normalizedStatus"), "attempts", turn.Get("attempts"), "failureClass", turn.Get("failureClass"), "retryClass", turn.Get("retryClass"), "error", turn.Get("error"))
			}
			commands := []string{}
			if session != "" {
				commands = append(commands, "aios hud --session "+session+" --preset full", "aios orchestrate --session "+session+" --dispatch local --execute dry-run --format json")
				if teamProvider {
					commands = append(commands, "aios team --resume "+session+" --retry-blocked --provider "+strings.TrimSpace(provider)+" --workers 2 --dry-run")
				}
			}
			lessons = append(lessons, object("schemaVersion", 1, "kind", t.kind, "jobId", t.from.Get("jobId"), "role", t.from.Get("role"), "jobType", t.from.Get("jobType"), "workItemRefs", unique(refs), "from", part(pair.from, t.from), "to", part(pair.to, t.to), "hint", lessonHint(t.kind, s(t.from.Get("failureClass")), s(t.from.Get("error"))), "suggestedCommands", commands))
		}
	}
	return lessons
}

func lessonHint(kind, failure, errorText string) string {
	if kind == "regression" {
		return "Regression detected (done -> blocked). Check recent changes or environment drift before continuing parallel execution."
	}
	if kind != "repeat-blocked" {
		return ""
	}
	switch failure {
	case "ownership-policy":
		return "Repeated file policy/ownership blockage. Check phase canEditFiles + ownedPathPrefixes and ensure touched files are within allowed prefixes."
	case "contract":
		return "Repeated handoff contract blockage. Ensure the subagent outputs a single JSON object conforming to agent-handoff.schema.json (no surrounding text)."
	case "timeout":
		return "Repeated timeout blockage. Split the work-item, reduce scope, or add a timeout budget gate before retries."
	case "dependency-blocked":
		return "Blocked by dependency. Ensure upstream jobs ran successfully and that retry scope includes required dependencies."
	}
	if errorText != "" {
		return "Repeated blockage: " + clip(errorText, 160)
	}
	return "Repeated blockage detected. Inspect the dispatch artifact and stabilize the failing job before retrying."
}
