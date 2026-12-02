package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"regexp"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	jv "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type ContextRequest struct {
	Root    string
	Plan    json.RawMessage
	TaskID  string
	Session string
	Budget  int
	Mode    string
	Persist bool
}
type ContextObservation struct {
	Text                  string
	Redactions            []string
	Packet, Receipt       json.RawMessage
	PacketRef, ReceiptRef string
	Assembly, Preflight   json.RawMessage
}

// ContextPort belongs to the canonical memory/context-delivery owner. Team only
// selects declared tasks and projects its public observe/reconcile result.
type ContextPort interface {
	Prepare(context.Context, ContextRequest) (ContextObservation, error)
	Begin(context.Context, ContextRequest, ContextObservation) (json.RawMessage, error)
	Finalize(context.Context, ContextRequest, ContextObservation, json.RawMessage) (json.RawMessage, error)
}
type contextPreparation struct {
	request     ContextRequest
	observation ContextObservation
	mutation    json.RawMessage
	planTasks   []jv.Value
	report      map[string]any
	observed    bool
}

func taskStatus(task jv.Value) string {
	return jv.First(task.Get("status"), jv.Str("pending")).String()
}
func topologicalTasks(tasks []jv.Value) []jv.Value {
	indices := map[string]int{}
	degree := make([]int, len(tasks))
	dependents := make([][]int, len(tasks))
	for n, task := range tasks {
		if id := text(task.Get("id")); id != "" {
			if _, ok := indices[id]; !ok {
				indices[id] = n
			}
		}
	}
	for n, task := range tasks {
		seen := map[string]bool{}
		for _, raw := range task.Get("dependsOn").Items {
			id := text(raw)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			if parent, ok := indices[id]; ok {
				degree[n]++
				dependents[parent] = append(dependents[parent], n)
			}
		}
	}
	ready := []int{}
	for n, d := range degree {
		if d == 0 {
			ready = append(ready, n)
		}
	}
	ordered := []jv.Value{}
	seen := map[int]bool{}
	for len(ready) > 0 {
		n := ready[0]
		ready = ready[1:]
		if seen[n] {
			continue
		}
		seen[n] = true
		ordered = append(ordered, tasks[n])
		for _, dependent := range dependents[n] {
			degree[dependent]--
			if degree[dependent] == 0 {
				ready = append(ready, dependent)
				sort.Ints(ready)
			}
		}
	}
	for n, task := range tasks {
		if !seen[n] {
			ordered = append(ordered, task)
		}
	}
	return ordered
}
func selectTask(tasks []jv.Value, requested string) (jv.Value, string) {
	eligible := []jv.Value{}
	for _, task := range tasks {
		if state := taskStatus(task); state != "done" && state != "skipped" {
			eligible = append(eligible, task)
		}
	}
	if requested != "" {
		for _, task := range eligible {
			if jv.First(task.Get("id"), jv.Str("")).String() == requested {
				return task, ""
			}
		}
		return jv.Value{}, "context_task_not_found"
	}
	pending := []jv.Value{}
	for _, task := range topologicalTasks(tasks) {
		if taskStatus(task) == "pending" {
			pending = append(pending, task)
		}
	}
	for _, task := range pending {
		if task.Get("contextRequirements").Kind == jv.ArrayKind && len(task.Get("contextRequirements").Items) > 0 {
			return task, ""
		}
	}
	if len(pending) > 0 {
		return pending[0], ""
	}
	if len(eligible) == 1 {
		return eligible[0], ""
	}
	if len(eligible) == 0 {
		return jv.Value{}, "no_eligible_context_task"
	}
	return jv.Value{}, "ambiguous_context_task"
}

func (h *Host) prepareContext(ctx context.Context, o application.Options, inspection workflow.PlanInspection) (contextPreparation, error) {
	p := contextPreparation{report: map[string]any{"status": "not_applicable", "reason": "no_active_structured_plan"}}
	if !inspection.LegacyView.Present || inspection.LegacyView.Null || len(inspection.LegacyView.Value) == 0 {
		return p, nil
	}
	plan, err := jv.Parse(inspection.LegacyView.Value)
	if err != nil || plan.Nullish() {
		return p, nil
	}
	tasks := plan.Get("tasks").Items
	selected, reason := selectTask(tasks, o.ContextTask)
	active := map[string]any{"relativePath": jv.First(plan.Get("relativePath"), jv.Str("")).String(), "sessionId": jv.First(plan.Get("sessionId"), jv.Str("")).String()}
	if selected.Nullish() {
		ids := []string{}
		for _, task := range tasks {
			if state := taskStatus(task); state != "done" && state != "skipped" {
				ids = append(ids, jv.First(task.Get("id"), jv.Str("")).String())
			}
		}
		p.planTasks = tasks
		p.report = map[string]any{"status": "not_applicable", "reason": reason, "activePlan": active, "eligibleTaskIds": ids}
		return p, nil
	}
	p.request = ContextRequest{Root: h.config.Context.Workspace, Plan: inspection.LegacyView.Value, TaskID: selected.Get("id").String(), Budget: o.ContextBudget, Mode: "observe", Persist: true}
	if h.config.ContextDelivery == nil {
		err = errors.New("canonical execution-context delivery adapter unavailable")
	} else {
		p.observation, err = h.config.ContextDelivery.Prepare(ctx, p.request)
	}
	if err != nil {
		p.report = map[string]any{"status": "observation_error", "reason": "context_assembly_failed", "error": err.Error()}
		return p, nil
	}
	assembly := jv.Obj()
	if len(p.observation.Assembly) > 0 {
		assembly, err = jv.Parse(p.observation.Assembly)
		if err != nil {
			return p, err
		}
	}
	public := jv.Obj()
	for _, key := range []string{"evidenceSource", "evidenceTrust", "budget", "projectionDecisionDigest", "deliveryUnits", "deliveryDigest", "sources"} {
		public.Set(key, assembly.Get(key))
	}
	public.Set("brokerVerified", jv.Bool(false))
	var preflight any
	if len(p.observation.Preflight) > 0 {
		value, err := jv.Parse(p.observation.Preflight)
		if err != nil {
			return p, err
		}
		preflight = value
	}
	p.observed = true
	p.planTasks = tasks
	p.report = map[string]any{"status": "observed", "activePlan": active, "taskId": p.request.TaskID, "packetRef": p.observation.PacketRef, "receiptRef": p.observation.ReceiptRef, "assembly": public, "preflight": preflight}
	return p, nil
}

func (h *Host) finalizeContext(ctx context.Context, o application.Options, p contextPreparation) any {
	if !p.observed || len(p.observation.Packet) == 0 {
		return p.report
	}
	request := p.request
	if o.Session != "" {
		request.Session = o.Session
	} else if len(p.observation.Packet) > 0 {
		if packet, err := jv.Parse(p.observation.Packet); err == nil {
			request.Session = text(packet.Get("plan").Get("sessionId"))
		}
	}
	if request.Session == "" {
		request.Session = "orchestrate"
	}
	raw, err := h.config.ContextDelivery.Finalize(ctx, request, p.observation, p.mutation)
	if err != nil {
		p.report["reconciliation"] = map[string]any{"status": "observation_error", "reason": "context_reconciliation_failed", "error": err.Error()}
		return p.report
	}
	value, err := jv.Parse(raw)
	if err != nil {
		p.report["reconciliation"] = map[string]any{"status": "observation_error", "reason": "context_reconciliation_failed", "error": err.Error()}
	} else {
		p.report["reconciliation"] = value
	}
	return p.report
}

func contextBytes(p contextPreparation) (json.RawMessage, error) {
	if strings.TrimSpace(p.observation.Text) == "" {
		return nil, nil
	}
	return jv.MarshalJSONValue(map[string]any{"text": p.observation.Text, "redactionTexts": p.observation.Redactions, "packetRef": p.observation.PacketRef, "receiptRef": p.observation.ReceiptRef, "taskId": p.request.TaskID})
}

func planTaskItems(tasks []jv.Value) []dag.WorkItem {
	normal := func(v jv.Value) string { return strings.TrimSpace(jv.Coalesce(v, jv.Str("")).String()) }
	items := []dag.WorkItem{}
	for _, task := range tasks {
		if !task.Truthy() || taskStatus(task) == "done" || taskStatus(task) == "skipped" {
			continue
		}
		n := len(items) + 1
		id, title := normal(task.Get("id")), normal(task.Get("title"))
		if title == "" {
			title = id
		}
		if title == "" {
			title = "Work item " + jv.Num(float64(n)).String()
		}
		if id == "" {
			id = "wi." + jv.Num(float64(n)).String()
		}
		kind := normal(task.Get("type"))
		if kind == "" {
			kind = "general"
		}
		deps := []string{}
		for _, dep := range task.Get("dependsOn").Items {
			if v := normal(dep); v != "" {
				deps = append(deps, v)
			}
		}
		hints := []string{}
		for _, raw := range append(append([]jv.Value{}, task.Get("targets").Items...), task.Get("allowedWrites").Items...) {
			candidate := strings.TrimRight(strings.TrimLeft(normal(raw), "`\"'([{<"), "`\"')]}>.,;:!?")
			if candidate == "" || regexp.MustCompile(`(?i)^[a-z]+://`).MatchString(candidate) {
				continue
			}
			candidate = dag.NormalizePath(candidate)
			if candidate == "" || strings.HasPrefix(candidate, "../") || strings.HasPrefix(candidate, "~/") || regexp.MustCompile(`(?i)^[a-z]:/`).MatchString(candidate) {
				continue
			}
			hints = addString(hints, candidate)
		}
		items = append(items, dag.WorkItem{ID: id, Title: title, Summary: title, Type: kind, Source: "active-plan", Status: "queued", Depends: deps, Hints: hints, Acceptance: normal(task.Get("acceptance"))})
	}
	if len(items) < 2 {
		return nil
	}
	return dag.NormalizeItems(items)
}
