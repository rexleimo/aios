package dag

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"regexp"
	"strings"
)

// BlueprintJSON is copied byte-for-byte from the admitted product specification.
//
//go:embed blueprints.json
var BlueprintJSON []byte

const PhaseExecutor = "local-phase"
const MergeExecutor = "local-merge-gate"

type BlueprintSpec struct {
	Roles map[string]struct {
		Responsibility string   `json:"responsibility"`
		Ownership      string   `json:"ownership"`
		Editable       bool     `json:"canEditFiles"`
		Prefixes       []string `json:"ownedPathPrefixes"`
	} `json:"roles"`
	Blueprints map[string]struct {
		Description string `json:"description"`
		Phases      []struct{ ID, Role, Mode, Group string }
	} `json:"blueprints"`
}

func Blueprint(raw []byte, name, title, summary string, items []WorkItem) (Plan, error) {
	var spec BlueprintSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return Plan{}, err
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = "feature"
	}
	bp, ok := spec.Blueprints[name]
	if !ok {
		return Plan{}, fmt.Errorf("orchestrate blueprint must be one of: feature, bugfix, refactor, security")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Untitled task"
	}
	if len(items) == 0 {
		items = Decompose(title, summary)
	}
	items = NormalizeItems(items)
	p := Plan{Blueprint: name, Description: bp.Description, Title: title, Context: strings.TrimSpace(summary), WorkItems: items, Phases: []Phase{}}
	labels := map[string]string{"planner": "Planner", "implementer": "Implementer", "reviewer": "Reviewer", "security-reviewer": "Security Reviewer"}
	for n, v := range bp.Phases {
		r := spec.Roles[v.Role]
		var group *string
		if v.Group != "" {
			g := v.Group
			group = &g
		}
		p.Phases = append(p.Phases, Phase{Step: n + 1, ID: v.ID, Role: v.Role, Mode: v.Mode, Group: group, Label: labels[v.Role], Responsibility: r.Responsibility, Ownership: r.Ownership, Editable: r.Editable, Prefixes: append([]string{}, r.Prefixes...)})
	}
	return p, nil
}
func NormalizePath(p string) string {
	return strings.TrimLeft(strings.TrimPrefix(strings.ReplaceAll(text16.TrimSpace(p), "\\", "/"), "./"), "/")
}
func prefixes(raw []string) []string {
	out := []string{}
	for _, p := range raw {
		out = append(out, NormalizePath(p))
	}
	return out
}
func Admission(p Plan) error {
	for _, phase := range p.Phases {
		if phase.Mode != "parallel" || !phase.Editable {
			continue
		}
		ps := prefixes(phase.Prefixes)
		wild := len(ps) == 0
		for _, v := range ps {
			if v == "" {
				wild = true
			}
		}
		if wild {
			return fmt.Errorf("Parallel editable phase %q requires explicit ownedPathPrefixes (wildcard \"\" is not allowed).", phase.ID)
		}
	}
	return nil
}

var segmentInvalid = regexp.MustCompile(`[^a-z0-9._-]+`)
var repeatedDash = regexp.MustCompile(`-+`)

func Segment(v string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	s = segmentInvalid.ReplaceAllString(s, "-")
	s = strings.Trim(repeatedDash.ReplaceAllString(s, "-"), "-")
	if s == "" {
		s = "item"
	}
	return s
}
func unique(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range values {
		if s != "" && !seen[s] {
			out = append(out, s)
			seen[s] = true
		}
	}
	return out
}
func BoundedQueue(phase Phase, items []WorkItem, upstream []string, parallel int) []QueueEntry {
	parallel = max(1, parallel)
	out := []QueueEntry{}
	seen := map[string]string{}
	for n, item := range items {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			id = fmt.Sprintf("wi.%d", n+1)
		}
		job := "phase." + phase.ID + "." + Segment(id)
		deps := []string{}
		if n < parallel {
			deps = append(deps, upstream...)
		} else {
			deps = append(deps, out[n-parallel].JobID)
		}
		for _, dep := range item.Depends {
			if old := seen[dep]; old != "" {
				deps = append(deps, old)
			}
		}
		out = append(out, QueueEntry{phase.ID + "." + id, phase.ID, phase.Role, id, job, unique(deps), "queued"})
		seen[id] = job
	}
	return out
}
func phaseJob(p Plan, phase Phase, deps []string, target string) Job {
	refs := []string{}
	for _, w := range p.WorkItems {
		if w.ID != "" {
			refs = append(refs, w.ID)
		}
	}
	step, id := phase.Step, phase.ID
	inputs := []string{"orchestration-plan"}
	if len(p.ExecutionContext) > 0 {
		inputs = append(inputs, "execution-context-delivery")
	}
	if p.HasOverlay {
		inputs = append(inputs, "learn-eval-overlay")
	}
	return Job{"phase." + id, "phase", &step, &id, phase.Role, phase.Label, phase.Mode, phase.Group, append([]string{}, deps...), "pending", []string{"handoff"}, Launch{Executor: PhaseExecutor, RequiresModel: true, Agent: "rex-" + phase.Role, Inputs: inputs, OutputType: "handoff", Target: target, WorkRefs: refs, Editable: phase.Editable, Prefixes: prefixes(phase.Prefixes), Prompt: phase.Label + ": " + phase.Responsibility + " Ownership: " + phase.Ownership}}
}
func mergeJob(group string, deps []string) Job {
	return Job{ID: "merge." + group, Type: "merge-gate", Role: "merge-gate", Label: "Merge Gate", Mode: "sequential", Group: &group, Depends: append([]string{}, deps...), Status: "pending", Outputs: []string{"merged-handoff"}, Launch: Launch{Executor: MergeExecutor, Inputs: []string{"parallel-handoffs"}, OutputType: "merged-handoff", Prompt: "Validate handoff statuses and overlapping file ownership before merge.", BlockStatuses: []string{"blocked", "needs-input"}, Conflict: "overlapping file ownership blocks parallel merge"}}
}
func LocalPlan(p Plan) (Dispatch, error) {
	if err := Admission(p); err != nil {
		return Dispatch{}, err
	}
	d := Dispatch{Mode: "local", WorkItems: p.WorkItems, Queue: Queue{Max: 2, Entries: []QueueEntry{}}, Notes: []string{"Skeleton only; no model runtime is invoked."}, Jobs: []Job{}, PhaseExecutor: json.RawMessage(`{"requested_executor":null,"applied_executor":"local-phase","reason":"default_phase_executor","fallback_applied":false}`), MergeGate: json.RawMessage(`{"blockStatuses":["blocked","needs-input"],"conflictRule":"overlapping file ownership blocks parallel merge"}`)}
	if p.Serial {
		d.Notes = append(d.Notes, "Policy applied: serial-only; grouped parallel phases are emitted as sequential jobs.")
	}
	upstream := []string{}
	group := ""
	groupDeps := []string{}
	groupJobs := []string{}
	flush := func() {
		if group == "" {
			return
		}
		if len(groupJobs) > 1 {
			j := mergeJob(group, groupJobs)
			d.Jobs = append(d.Jobs, j)
			upstream = []string{j.ID}
		} else {
			for n := range d.Jobs {
				if d.Jobs[n].ID == groupJobs[0] {
					d.Jobs[n].Launch.Target = "next-phase"
				}
			}
			upstream = append([]string{}, groupJobs...)
		}
		group = ""
		groupJobs = nil
	}
	for _, phase := range p.Phases {
		// The source captures this before flushing an open group. Preserve that order.
		phaseDeps := append([]string{}, upstream...)
		if phase.Mode == "parallel" && phase.Group != nil && !p.Serial {
			if group != *phase.Group {
				flush()
				group = *phase.Group
				groupDeps = append([]string{}, upstream...)
			}
			j := phaseJob(p, phase, groupDeps, "merge-gate")
			d.Jobs = append(d.Jobs, j)
			groupJobs = append(groupJobs, j.ID)
			continue
		}
		flush()
		if phase.Editable && len(p.WorkItems) > 1 {
			entries := BoundedQueue(phase, p.WorkItems, phaseDeps, 2)
			upstream = []string{}
			for n, q := range entries {
				j := phaseJob(p, phase, q.Depends, "next-phase")
				j.ID = q.JobID
				j.Launch.WorkRefs = []string{q.ItemID}
				j.Launch.WorkID = q.ItemID
				if len(p.WorkItems[n].Hints) > 0 {
					j.Launch.Prefixes = prefixes(p.WorkItems[n].Hints)
				}
				if p.Serial && phase.Mode == "parallel" {
					j.Mode = "sequential"
					j.Group = nil
				}
				d.Jobs = append(d.Jobs, j)
				upstream = append(upstream, j.ID)
			}
			d.Queue.Entries = append(d.Queue.Entries, entries...)
			continue
		}
		j := phaseJob(p, phase, phaseDeps, "next-phase")
		if p.Serial && phase.Mode == "parallel" {
			j.Mode = "sequential"
			j.Group = nil
		}
		if phase.Editable && len(p.WorkItems) == 1 {
			item := p.WorkItems[0]
			j.Launch.WorkRefs = []string{item.ID}
			j.Launch.WorkID = item.ID
			if len(item.Hints) > 0 {
				j.Launch.Prefixes = prefixes(item.Hints)
			}
			d.Queue.Entries = append(d.Queue.Entries, QueueEntry{phase.ID + "." + item.ID, phase.ID, phase.Role, item.ID, j.ID, phaseDeps, "queued"})
		}
		d.Jobs = append(d.Jobs, j)
		upstream = []string{j.ID}
	}
	flush()
	d.Queue.Enabled = len(d.Queue.Entries) > 0
	return d, nil
}
