package dag

import (
	"encoding/json"
	"fmt"
	"strings"
)

type OwnershipViolation struct {
	File string `json:"filePath"`
	Role string `json:"fromRole"`
	Rule string `json:"rule"`
}
type Conflict struct {
	File   string   `json:"filePath"`
	Owners []string `json:"owners"`
}
type MergeResult struct {
	OK              bool                 `json:"ok"`
	Blocked         []Handoff            `json:"blocked"`
	Violations      []OwnershipViolation `json:"ownershipViolations"`
	Conflicts       []Conflict           `json:"conflicts"`
	Findings        []string             `json:"mergedFindings"`
	Recommendations []string             `json:"mergedRecommendations"`
	Files           []string             `json:"touchedFiles"`
}

func MergeHandoffs(handoffs []Handoff) (MergeResult, error) {
	result := MergeResult{Blocked: []Handoff{}, Violations: []OwnershipViolation{}, Conflicts: []Conflict{}, Findings: []string{}, Recommendations: []string{}, Files: []string{}}
	var spec BlueprintSpec
	if err := json.Unmarshal(BlueprintJSON, &spec); err != nil {
		return result, err
	}
	owners := map[string]string{}
	for _, h := range handoffs {
		missing := []string{}
		for _, v := range []struct{ key, value string }{{"fromRole", h.From}, {"toRole", h.To}, {"taskTitle", h.Task}, {"contextSummary", h.Context}} {
			if strings.TrimSpace(v.value) == "" {
				missing = append(missing, v.key+" is required")
			}
		}
		if len(missing) > 0 {
			return result, fmt.Errorf("Invalid handoff payload: %s", strings.Join(missing, "; "))
		}
		if h.Status == "blocked" || h.Status == "needs-input" {
			result.Blocked = append(result.Blocked, h)
		}
		policy := spec.Roles[strings.ToLower(strings.TrimSpace(h.From))]
		for _, file := range h.Files {
			file = strings.TrimLeft(NormalizePath(file), "/")
			if file == "" {
				continue
			}
			if !policy.Editable {
				result.Violations = append(result.Violations, OwnershipViolation{file, h.From, "role is read-only"})
			} else {
				allowed := false
				for _, prefix := range policy.Prefixes {
					allowed = allowed || strings.HasPrefix(file, prefix)
				}
				if !allowed {
					prefix := strings.Join(policy.Prefixes, ", ")
					if prefix == "" {
						prefix = "none"
					}
					result.Violations = append(result.Violations, OwnershipViolation{file, h.From, "path not under owned prefixes (" + prefix + ")"})
				}
			}
			previous, found := owners[file]
			if found && previous != h.From {
				result.Conflicts = append(result.Conflicts, Conflict{file, []string{previous, h.From}})
				continue
			}
			if !found {
				result.Files = append(result.Files, file)
			}
			owners[file] = h.From
		}
		result.Findings = append(result.Findings, h.Findings...)
		result.Recommendations = append(result.Recommendations, h.Recommendations...)
	}
	result.OK = len(result.Blocked) == 0 && len(result.Conflicts) == 0 && len(result.Violations) == 0
	return result, nil
}
func Merge(p Plan, j Job, deps []Run) Run {
	handoffs := []Handoff{}
	for _, r := range deps {
		if r.Output.Payload == nil {
			return Blocked(j, deps, "Missing upstream handoff payloads; merge-gate cannot run")
		}
		handoffs = append(handoffs, *r.Output.Payload)
	}
	result, err := MergeHandoffs(handoffs)
	if err != nil {
		return Blocked(j, deps, err.Error())
	}
	status := "completed"
	verb := "passed"
	if !result.OK {
		status = "blocked"
		verb = "blocked"
	}
	group := ""
	if j.Group != nil {
		group = *j.Group
	}
	h := EmptyHandoff(status, "merge-gate", "complete", p.Title, "Merge gate "+verb+" for "+group+".")
	h.Findings = result.Findings
	h.Files = result.Files
	h.Recommendations = result.Recommendations
	if !result.OK {
		parts := []string{}
		if len(result.Blocked) > 0 {
			parts = append(parts, fmt.Sprintf("%d blocked handoff(s)", len(result.Blocked)))
		}
		if len(result.Violations) > 0 {
			parts = append(parts, fmt.Sprintf("%d ownership violation(s)", len(result.Violations)))
		}
		if len(result.Conflicts) > 0 {
			parts = append(parts, fmt.Sprintf("%d file conflict(s)", len(result.Conflicts)))
		}
		h.Questions = []string{"Please resolve " + strings.Join(parts, ", ") + " before automation merges these parallel results."}
	}
	return Run{ID: j.ID, Type: j.Type, Role: j.Role, Executor: j.Launch.Executor, Label: j.Launch.Executor, Depends: j.Depends, Status: status, Input: InputSummary{len(deps), j.Launch.Inputs}, Output: Output{Type: j.Launch.OutputType, Payload: &h}}
}
