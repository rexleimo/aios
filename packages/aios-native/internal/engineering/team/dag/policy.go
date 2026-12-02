package dag

import (
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"strings"
)

type FileVerdict struct {
	OK         bool     `json:"ok"`
	Violations []string `json:"violations"`
}

func FilePolicy(payload Handoff, phase Phase, job Job) FileVerdict {
	ps := OwnedPrefixes(phase, job)
	violations := []string{}
	for _, raw := range payload.Files {
		file := NormalizePath(raw)
		if file == "" {
			continue
		}
		reason := ""
		switch {
		case !phase.Editable:
			reason = "role is read-only for this phase"
		case len(ps) == 0:
			reason = "ownedPathPrefixes missing for editable phase"
		default:
			allowed := false
			for _, prefix := range ps {
				if prefix == "" || file == prefix || strings.HasPrefix(file, strings.TrimSuffix(prefix, "/")+"/") {
					allowed = true
					break
				}
			}
			if !allowed {
				reason = "not under ownedPathPrefixes: " + strings.Join(ps, ", ")
			}
		}
		if reason != "" {
			violations = append(violations, file+" ("+reason+")")
		}
	}
	return FileVerdict{len(violations) == 0, violations}
}
func Blocked(j Job, deps []Run, reason string) Run {
	return Run{ID: j.ID, Type: j.Type, Role: j.Role, Executor: j.Launch.Executor, Label: j.Launch.Executor, Depends: append([]string{}, j.Depends...), Status: "blocked", Input: InputSummary{len(deps), j.Launch.Inputs}, Output: Output{Type: j.Launch.OutputType, Error: reason}}
}
func EmptyHandoff(status, role, target, task, summary string) Handoff {
	return Handoff{1, status, role, target, task, summary, []string{}, []string{}, []string{}, []string{}}
}
func OwnedPrefixes(phase Phase, job Job) []string {
	ps := prefixes(job.Launch.Prefixes)
	if len(ps) == 0 {
		ps = prefixes(phase.Prefixes)
	}
	return ps
}
func handoffText(value p.Value) string {
	if value.Nullish() {
		return ""
	}
	return strings.TrimSpace(value.String())
}
func handoffList(value p.Value) []string {
	out := []string{}
	if value.Kind == p.ArrayKind {
		for _, item := range value.Items {
			if text := handoffText(item); text != "" {
				out = append(out, text)
			}
		}
		return out
	}
	if text := handoffText(value); text != "" {
		out = append(out, text)
	}
	return out
}

func NormalizeHandoff(raw p.Value) Handoff {
	status := "ready"
	v := raw.Get("status")
	if v.Kind == p.StringKind {
		switch v.Text {
		case "ready", "blocked", "needs-input", "completed":
			status = v.Text
		}
	}
	return Handoff{1, status, handoffText(raw.Get("fromRole")), handoffText(raw.Get("toRole")), handoffText(raw.Get("taskTitle")), handoffText(raw.Get("contextSummary")), handoffList(raw.Get("findings")), handoffList(raw.Get("filesTouched")), handoffList(raw.Get("openQuestions")), handoffList(raw.Get("recommendations"))}
}
func (h Handoff) MarshalJSON() ([]byte, error) {
	list := func(items []string) p.Value {
		v := p.Arr()
		for _, item := range items {
			v.Items = append(v.Items, p.Str(item))
		}
		return v
	}
	return p.Stringify(p.Obj(p.Field("schemaVersion", p.Num(float64(h.SchemaVersion))), p.Field("status", p.Str(h.Status)), p.Field("fromRole", p.Str(h.From)), p.Field("toRole", p.Str(h.To)), p.Field("taskTitle", p.Str(h.Task)), p.Field("contextSummary", p.Str(h.Context)), p.Field("findings", list(h.Findings)), p.Field("filesTouched", list(h.Files)), p.Field("openQuestions", list(h.Questions)), p.Field("recommendations", list(h.Recommendations))), 0)
}
func AutoReview(p Plan, j Job, deps []Run) (Run, bool) {
	if (j.Role != "reviewer" && j.Role != "security-reviewer") || len(deps) == 0 {
		return Run{}, false
	}
	for _, r := range deps {
		if r.Status != "completed" || r.Output.Payload == nil || len(r.Output.Payload.Files) > 0 {
			return Run{}, false
		}
	}
	summary := "Auto-completed no-op review: upstream handoffs touched no files."
	h := EmptyHandoff("completed", j.Role, j.Launch.Target, p.Title, summary)
	ids := []string{}
	for _, r := range deps {
		ids = append(ids, r.ID)
	}
	h.Findings = []string{fmt.Sprintf("Skipped model invocation because %d upstream handoff(s) reported no file changes.", len(deps)), "Upstream jobs: " + strings.Join(ids, ", ")}
	elapsed := int64(0)
	return Run{ID: j.ID, Type: j.Type, Role: j.Role, Executor: j.Launch.Executor, Label: j.Launch.Executor, Depends: j.Depends, Status: "completed", Elapsed: &elapsed, Input: InputSummary{len(deps), j.Launch.Inputs}, Output: Output{Type: j.Launch.OutputType, Payload: &h, Raw: summary}}, true
}
