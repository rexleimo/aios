package planning

import (
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type Action struct {
	Type     string  `json:"type"`
	SourceID *string `json:"sourceId"`
	Command  string  `json:"action"`
}
type ActionResult struct {
	Type     string  `json:"type"`
	SourceID *string `json:"sourceId"`
	Command  string  `json:"action"`
	Status   string  `json:"status"`
	Runner   string  `json:"runner"`
	Summary  string  `json:"summary"`
	ExitCode *int    `json:"exitCode"`
}
type Preflight struct {
	Mode    string         `json:"mode"`
	Results []ActionResult `json:"results"`
}
type Preference struct {
	Executor   string  `json:"executor"`
	Confidence string  `json:"confidence"`
	Count      float64 `json:"observedCount"`
	Source     string  `json:"source"`
}
type Policy struct {
	Status      string       `json:"status"`
	Parallelism string       `json:"parallelism"`
	Blockers    []string     `json:"blockerIds"`
	Advisories  []string     `json:"advisoryIds"`
	Actions     []Action     `json:"requiredActions"`
	Preferences []Preference `json:"executorPreferences"`
	Notes       []string     `json:"notes"`
}

func text(v j.Value) string { return text16.TrimSpace(j.First(v, j.Str("")).JSString()) }
func numeric(v j.Value) float64 {
	if v.Kind != j.Number {
		return 0
	}
	return v.Num
}
func has(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func addString(values []string, value string) []string {
	if value != "" && !has(values, value) {
		return append(values, value)
	}
	return values
}
func sourceAction(kind, command, source string) Action {
	var id *string
	if source != "" {
		id = &source
	}
	return Action{Type: kind, Command: command, SourceID: id}
}

func BuildPolicy(report, overlay j.Value, dispatch *dag.Dispatch, runs []dag.Run, hasRun bool, runError string, runOK bool) *Policy {
	if report.Nullish() && overlay.Nullish() && dispatch == nil && !hasRun {
		return nil
	}
	recs := report.Get("recommendations").Get("all")
	if overlay.Get("appliedRecommendations").Kind == j.Array {
		recs = overlay.Get("appliedRecommendations")
	}
	fix, observe := []j.Value{}, []j.Value{}
	for _, rec := range recs.Items {
		switch rec.Get("kind").Text {
		case "fix":
			fix = append(fix, rec)
		case "observe":
			observe = append(observe, rec)
		}
	}
	signals := report.Get("signals").Get("dispatch")
	currentBlocked := 0
	for _, run := range runs {
		if run.Status == "blocked" {
			currentBlocked++
		}
	}
	blockedPath := numeric(signals.Get("blockedRuns")) > 0 || numeric(signals.Get("blockedJobs")) > 0 || currentBlocked > 0
	for _, rec := range fix {
		blockedPath = blockedPath || text(rec.Get("targetId")) == "runbook.dispatch-merge-triage"
	}
	session := text(j.First(report.Get("session").Get("sessionId"), overlay.Get("sourceSessionId")))
	command := "aios doctor"
	if session != "" {
		command = "aios orchestrate --session " + session + " --dispatch local --execute dry-run --format json"
	}
	appendFix := func(id, command string) {
		for _, rec := range fix {
			if text(rec.Get("targetId")) == id {
				return
			}
		}
		fix = append(fix, j.Obj(j.Field("kind", j.Str("fix")), j.Field("targetId", j.Str(id)), j.Field("nextCommand", j.Str(command)), j.Field("nextArtifact", signals.Get("latestArtifactPath"))))
	}
	if blockedPath {
		appendFix("runbook.dispatch-merge-triage", command)
	}
	runtimeUnavailable := hasRun && !runOK && !blockedPath
	if runtimeUnavailable {
		if session == "" {
			command = "aios orchestrate --dispatch local --execute dry-run --format json"
		}
		appendFix("runbook.dispatch-runtime-unavailable", command)
	}
	p := &Policy{Status: "caution", Parallelism: "parallel-with-merge-gate", Blockers: []string{}, Advisories: []string{}, Actions: []Action{}, Preferences: []Preference{}, Notes: []string{}}
	if len(fix) > 0 {
		p.Status = "blocked"
		plural := "recommendation"
		if len(fix) != 1 {
			plural += "s"
		}
		p.Notes = append(p.Notes, "Blocked by "+j.Num(float64(len(fix))).JSString()+" fix "+plural+".")
	} else if numeric(signals.Get("runs")) > 0 || hasRun {
		p.Status = "ready"
		p.Notes = append(p.Notes, "Observed dispatch evidence is available for the current executor path.")
	} else {
		p.Notes = append(p.Notes, "No observed dispatch evidence yet; keep dispatch in caution mode.")
	}
	if blockedPath {
		p.Parallelism = "serial-only"
		p.Notes = append(p.Notes, "Observed merge-gate blockage suggests serial triage before parallel execution.")
	}
	if runtimeUnavailable {
		runError = text16.TrimSpace(runError)
		if runError == "" {
			runError = "runtime returned ok=false"
		}
		p.Notes = append(p.Notes, "Dispatch runtime execution is blocked: "+runError+".")
	}
	for _, rec := range fix {
		p.Blockers = addString(p.Blockers, text(rec.Get("targetId")))
	}
	for _, rec := range observe {
		p.Advisories = addString(p.Advisories, text(rec.Get("targetId")))
	}
	all := append([]j.Value{}, fix...)
	for _, rec := range recs.Items {
		if rec.Get("kind").Text != "fix" {
			all = append(all, rec)
		}
	}
	seen := map[string]bool{}
	for _, rec := range all {
		for _, field := range []struct{ key, kind string }{{"nextCommand", "command"}, {"nextArtifact", "artifact"}} {
			if !rec.Get(field.key).Truthy() {
				continue
			}
			command := rec.Get(field.key).JSString()
			key := field.kind + ":" + command
			if !seen[key] {
				seen[key] = true
				p.Actions = append(p.Actions, sourceAction(field.kind, command, text(rec.Get("targetId"))))
			}
		}
	}
	if dispatch != nil {
		counts := map[string]float64{}
		for _, item := range signals.Get("executorUsage").Items {
			if id := text(item.Get("executor")); id != "" {
				counts[id] = numeric(item.Get("count"))
			}
		}
		for _, run := range runs {
			if id := text16.TrimSpace(run.Executor); id != "" {
				counts[id]++
			}
		}
		ids := []string{}
		if dispatch.ExecutorDetails != nil && len(*dispatch.ExecutorDetails) > 0 {
			for _, raw := range *dispatch.ExecutorDetails {
				if v, err := j.Parse(raw); err == nil {
					ids = append(ids, text(v.Get("id")))
				}
			}
		} else if dispatch.Executors != nil {
			ids = append(ids, (*dispatch.Executors)...)
		}
		for _, id := range ids {
			confidence, source := "planned", "dispatch-plan"
			if counts[id] > 0 {
				confidence, source = "observed", "dispatch-evidence"
			}
			p.Preferences = append(p.Preferences, Preference{Executor: id, Confidence: confidence, Count: counts[id], Source: source})
		}
		collator := collate.New(language.AmericanEnglish)
		sort.SliceStable(p.Preferences, func(a, b int) bool {
			left, right := p.Preferences[a], p.Preferences[b]
			if left.Count != right.Count {
				return left.Count > right.Count
			}
			return collator.CompareString(left.Executor, right.Executor) < 0
		})
	}
	return p
}

func EffectivePolicy(raw *Policy, preflight *Preflight, report j.Value) *Policy {
	if raw == nil {
		return nil
	}
	p := *raw
	p.Blockers = append([]string{}, raw.Blockers...)
	p.Actions = append([]Action{}, raw.Actions...)
	p.Notes = append([]string{}, raw.Notes...)
	if preflight == nil || len(preflight.Results) == 0 {
		return &p
	}
	passed, failed, skipped := []string{}, []string{}, []string{}
	for _, result := range preflight.Results {
		if result.SourceID == nil || *result.SourceID == "" {
			continue
		}
		switch result.Status {
		case "passed":
			passed = addString(passed, *result.SourceID)
		case "failed":
			failed = addString(failed, *result.SourceID)
		case "skipped":
			skipped = addString(skipped, *result.SourceID)
		}
	}
	p.Blockers = []string{}
	resolved := []string{}
	for _, id := range raw.Blockers {
		if has(passed, id) {
			resolved = append(resolved, id)
		} else {
			p.Blockers = append(p.Blockers, id)
		}
	}
	p.Actions = []Action{}
	for _, action := range raw.Actions {
		if action.SourceID == nil || has(p.Blockers, *action.SourceID) {
			p.Actions = append(p.Actions, action)
		}
	}
	p.Status = "caution"
	if len(p.Blockers) > 0 {
		p.Status = "blocked"
	} else if numeric(report.Get("signals").Get("dispatch").Get("runs")) > 0 {
		p.Status = "ready"
	}
	p.Parallelism = "parallel-with-merge-gate"
	if has(p.Blockers, "runbook.dispatch-merge-triage") {
		p.Parallelism = "serial-only"
	}
	for _, entry := range []struct {
		ids    []string
		prefix string
	}{{resolved, "Preflight resolved blockers: "}, {failed, "Preflight still failing: "}, {skipped, "Preflight skipped: "}} {
		if len(entry.ids) > 0 {
			p.Notes = append(p.Notes, entry.prefix+strings.Join(entry.ids, ", ")+".")
		}
	}
	return &p
}

func ReleaseGuard(policy *Policy, preflight *Preflight) *Policy {
	if policy == nil || preflight == nil {
		return policy
	}
	failed := false
	for _, result := range preflight.Results {
		failed = failed || (result.SourceID != nil && *result.SourceID == "gate.release-health" && result.Status == "failed")
	}
	if !failed {
		return policy
	}
	p := *policy
	p.Blockers = addString(append([]string{}, policy.Blockers...), "gate.release-health")
	p.Actions = append([]Action{}, policy.Actions...)
	found := false
	for _, action := range p.Actions {
		found = found || (action.SourceID != nil && *action.SourceID == "gate.release-health")
	}
	if !found {
		p.Actions = append(p.Actions, sourceAction("command", "aios release-status --strict --format json", "gate.release-health"))
	}
	p.Status, p.Parallelism = "blocked", "serial-only"
	p.Notes = append(append([]string{}, policy.Notes...), "Preflight release health guard failed: resolve release-status strict gate before continuing.")
	return &p
}
