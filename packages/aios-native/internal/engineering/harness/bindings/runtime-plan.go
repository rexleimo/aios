package bindings

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/worktree"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	plan "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Runtime bookkeeping delegates every plan mutation to the canonical Workflow
// owner. It never scaffolds a plan, starts an activation or consumes Provider output.
type runtimePlan struct {
	host  *Host
	mu    sync.Mutex
	tasks map[string]string
}

func (p *runtimePlan) active(ctx context.Context) (j.Value, error) {
	inspection, err := p.host.Workflow.Host.Inspect(ctx)
	if err != nil {
		return j.Value{}, err
	}
	if !inspection.LegacyView.Present || inspection.LegacyView.Null {
		return j.Value{}, nil
	}
	value, err := j.Parse(inspection.LegacyView.Value)
	if err != nil {
		return j.Value{}, err
	}
	if !policy.Usable(value) {
		return j.Value{}, nil
	}
	return value, nil
}
func (p *runtimePlan) command(ctx context.Context, kind string, value j.Value) (j.Value, error) {
	raw, err := value.RawJSON()
	if err != nil {
		return j.Value{}, err
	}
	out, err := p.host.Workflow.Host.Plan(ctx, workflow.PlanOperation{Kind: workflow.PlanOperationKind(kind), Parameters: raw})
	if err != nil {
		return j.Value{}, err
	}
	return j.Parse(out)
}
func (p *runtimePlan) Prepare(ctx context.Context, in lifecycle.TurnInput) error {
	p.mu.Lock()
	delete(p.tasks, in.Session)
	p.mu.Unlock()
	v, err := p.active(ctx)
	if err != nil || v.Nullish() {
		return err
	}
	var task j.Value
	for _, candidate := range v.Get("tasks").Items {
		if candidate.Get("status").Text == "in_progress" {
			task = candidate
			break
		}
	}
	if task.Nullish() {
		for _, candidate := range v.Get("tasks").Items {
			if candidate.Get("status").Text == "pending" {
				task = candidate
				break
			}
		}
	}
	if task.Nullish() {
		return nil
	}
	id := task.Get("id").Text
	if task.Get("status").Text != "in_progress" {
		if _, err = p.command(ctx, "task", j.Obj(j.Field("taskId", j.Str(id)), j.Field("status", j.Str("in_progress")))); err != nil {
			return err
		}
	}
	p.mu.Lock()
	p.tasks[in.Session] = id
	p.mu.Unlock()
	return nil
}
func (p *runtimePlan) targetChanges(ctx context.Context, task j.Value) bool {
	targets := []string{}
	for _, v := range task.Get("targets").Items {
		if s := text16.TrimSpace(v.JSString()); s != "" {
			targets = append(targets, s)
		}
	}
	if len(targets) == 0 {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	changed, err := (worktree.NativeGit{Env: p.host.config.Caller.Env}).Run(ctx, p.host.config.Workspace, "diff", "--name-only")
	if err != nil {
		return false
	}
	names := map[string]bool{}
	for _, line := range strings.Split(changed, "\n") {
		names[text16.TrimSpace(line)] = true
	}
	for _, target := range targets {
		if filepath.IsAbs(target) {
			relative, err := filepath.Rel(p.host.config.Workspace, target)
			if err != nil {
				continue
			}
			target = relative
		}
		if names[target] {
			return true
		}
	}
	return false
}
func (p *runtimePlan) Complete(ctx context.Context, in lifecycle.TurnInput, i scheduling.Iteration) error {
	v, err := p.active(ctx)
	if err != nil || v.Nullish() {
		return err
	}
	p.mu.Lock()
	id := p.tasks[in.Session]
	delete(p.tasks, in.Session)
	p.mu.Unlock()
	if id == "" {
		id = i.TaskID
	}
	lines := append([]string{}, i.Evidence...)
	if summary := text16.TrimSpace(i.Summary); summary != "" {
		units := text16.Units(summary)
		if len(units) > 240 {
			units = units[:240]
		}
		lines = append(lines, "iter="+j.Num(float64(i.Iteration)).JSString()+" outcome="+i.Outcome+": "+text16.FromUnits(units))
	}
	for n, line := range lines {
		if n >= 5 {
			break
		}
		if line = text16.TrimSpace(line); line != "" {
			_, _ = p.command(ctx, "add-evidence", j.Obj(j.Field("kind", j.Str("note")), j.Field("value", j.Str(line))))
		}
	}
	hard := i.Outcome == "failed" || i.Outcome == "blocked" || i.FailureClass == "runtime-error" || i.FailureClass == "safety-gate" || i.FailureClass == "no-progress" || i.FailureClass == "tool-error"
	var task j.Value
	for _, candidate := range v.Get("tasks").Items {
		if candidate.Get("id").Text == id {
			task = candidate
			break
		}
	}
	if hard && id == "" {
		for _, candidate := range v.Get("tasks").Items {
			if candidate.Get("status").Text == "in_progress" {
				id = candidate.Get("id").Text
				break
			}
		}
	}
	success := !hard && (i.Outcome == "success" || i.Outcome == "completed" || i.Outcome == "done" || i.Outcome == "progress" || i.Outcome == "continue")
	status := ""
	if hard && id != "" {
		status = "blocked"
	} else if success && !task.Nullish() && (len(i.Evidence) > 0 || len(i.KeyChanges) > 0 || text16.TrimSpace(i.Summary) != "") && p.targetChanges(ctx, task) {
		status = "done"
	}
	if status != "" {
		if _, err = p.command(ctx, "task", j.Obj(j.Field("taskId", j.Str(id)), j.Field("status", j.Str(status)))); err != nil {
			return err
		}
	}
	inspection, err := p.host.Workflow.Host.Inspect(ctx)
	if err != nil {
		return err
	}
	next, err := j.Parse(inspection.LegacyView.Value)
	if err != nil {
		return err
	}
	if next.Nullish() {
		next = v
	}
	if in.Summary != nil {
		in.Summary["planProgress"] = plan.Progress(next)
		if id != "" {
			in.Summary["planTaskId"] = id
		} else {
			in.Summary["planTaskId"] = nil
		}
	}
	return nil
}
