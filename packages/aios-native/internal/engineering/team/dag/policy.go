package dag

import (
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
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
func handoffText(value j.Value) string {
	if value.Nullish() {
		return ""
	}
	return text16.TrimSpace(value.JSString())
}
func handoffList(value j.Value) []string {
	out := []string{}
	if value.Kind == j.Array {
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

// 中文注释：status 先按原值做闭集匹配，文本转换统一使用已有 jsonvalue，
// 保留嵌套数组 String() 和 UTF-16 孤立代理项，不做近似 trim/join。
func NormalizeHandoff(raw j.Value) Handoff {
	status := "ready"
	v := raw.Get("status")
	if v.Kind == j.String {
		switch v.Text {
		case "ready", "blocked", "needs-input", "completed":
			status = v.Text
		}
	}
	return Handoff{1, status, handoffText(raw.Get("fromRole")), handoffText(raw.Get("toRole")), handoffText(raw.Get("taskTitle")), handoffText(raw.Get("contextSummary")), handoffList(raw.Get("findings")), handoffList(raw.Get("filesTouched")), handoffList(raw.Get("openQuestions")), handoffList(raw.Get("recommendations"))}
}
func (h Handoff) MarshalJSON() ([]byte, error) {
	list := func(items []string) j.Value {
		v := j.Arr()
		for _, item := range items {
			v.Items = append(v.Items, j.Str(item))
		}
		return v
	}
	return j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(float64(h.SchemaVersion))), j.Field("status", j.Str(h.Status)), j.Field("fromRole", j.Str(h.From)), j.Field("toRole", j.Str(h.To)), j.Field("taskTitle", j.Str(h.Task)), j.Field("contextSummary", j.Str(h.Context)), j.Field("findings", list(h.Findings)), j.Field("filesTouched", list(h.Files)), j.Field("openQuestions", list(h.Questions)), j.Field("recommendations", list(h.Recommendations))), 0)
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
