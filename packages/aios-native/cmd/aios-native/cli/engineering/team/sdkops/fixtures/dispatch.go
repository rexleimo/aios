package fixtures

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// DispatchInput is the original finite dispatch-job fixture surface. It names
// jobs, dependencies and seed/blocked rows; it never supplies a scheduler,
// completion order or status policy.
type DispatchInput struct {
	Jobs           []string            `json:"jobs"`
	Dependencies   map[string][]string `json:"dependencies"`
	Concurrency    int                 `json:"concurrency"`
	ClientMode     string              `json:"clientMode"`
	Seeded         []string            `json:"seeded"`
	Blocked        []string            `json:"blocked"`
	ChildDependsOn []string            `json:"childDependsOn"`
	Job            string              `json:"job"`
	DependsOn      []string            `json:"dependsOn"`
}

// DispatchResult exposes the canonical scheduler's runs plus the actual start
// order observed at the leaf phase port.
type DispatchResult struct {
	Runs  []dag.Run `json:"runs"`
	Order []string  `json:"startOrder"`
}

type leafPhase struct {
	mu       sync.Mutex
	cond     *sync.Cond
	order    []string
	sequence []string
}

func (p *leafPhase) started(id string) bool {
	for _, seen := range p.order {
		if seen == id {
			return true
		}
	}
	return false
}

func (p *leafPhase) ExecutePhase(ctx context.Context, plan dag.Plan, job dag.Job, phase dag.Phase, deps []dag.Run) (dag.Run, error) {
	if err := ctx.Err(); err != nil {
		return dag.Run{}, err
	}
	p.mu.Lock()
	for _, earlier := range p.sequence {
		if earlier == job.ID {
			break
		}
		for !p.started(earlier) {
			p.cond.Wait()
		}
	}
	p.order = append(p.order, job.ID)
	p.cond.Broadcast()
	p.mu.Unlock()
	return dag.Run{
		ID: job.ID, Type: job.Type, Role: job.Role,
		Executor: job.Launch.Executor, Label: job.Launch.Executor,
		Depends: append([]string{}, job.Depends...), Status: "completed",
		Input:  dag.InputSummary{Count: len(deps), Types: job.Launch.Inputs},
		Output: dag.Output{Type: job.Launch.OutputType},
	}, nil
}

func dispatchJob(id string, depends []string, phaseID string) dag.Job {
	phase := phaseID
	return dag.Job{ID: id, Type: "phase", PhaseID: &phase, Role: "leaf", Status: "pending",
		Depends: depends, Launch: dag.Launch{Executor: "finite", Inputs: []string{}, OutputType: "handoff"}}
}

// DispatchJobs drives dag.Scheduler.Run over the finite fixture. The canonical
// scheduler owns ordering, dependency blocking and unresolved-cycle refusal.
func DispatchJobs(raw json.RawMessage) (DispatchResult, error) {
	var in DispatchInput
	if err := text16.Unmarshal(raw, &in); err != nil {
		return DispatchResult{}, err
	}
	concurrency := in.Concurrency
	if concurrency <= 0 {
		concurrency = 2
	}
	phase := dag.Phase{ID: "i", Mode: "sequential"}
	plan := dag.Plan{Title: "Original finite dispatch jobs", Phases: []dag.Phase{phase}}
	dispatch := dag.Dispatch{Mode: "parallel"}
	for _, id := range in.Seeded {
		dispatch.Seeds = append(dispatch.Seeds, dag.Run{ID: id, Status: "completed", Type: "phase", Role: "seed", Executor: "finite"})
	}
	switch {
	case len(in.Job) > 0:
		dispatch.Jobs = append(dispatch.Jobs, dispatchJob(in.Job, in.DependsOn, "i"))
	case len(in.ChildDependsOn) > 0:
		for _, id := range in.Blocked {
			dispatch.Jobs = append(dispatch.Jobs, dispatchJob(id, nil, "missing-phase"))
		}
		dispatch.Jobs = append(dispatch.Jobs, dispatchJob("child", in.ChildDependsOn, "i"))
	default:
		for _, id := range in.Jobs {
			dispatch.Jobs = append(dispatch.Jobs, dispatchJob(id, in.Dependencies[id], "i"))
		}
	}
	if len(dispatch.Jobs) == 0 {
		return DispatchResult{}, errors.New("finite dispatch fixture requires at least one job")
	}
	port := &leafPhase{}
	port.cond = sync.NewCond(&port.mu)
	for _, job := range dispatch.Jobs {
		if job.PhaseID != nil && *job.PhaseID == phase.ID {
			port.sequence = append(port.sequence, job.ID)
		}
	}
	runs, err := dag.Scheduler{Phases: port}.Run(context.Background(), plan, dispatch, concurrency)
	if err != nil {
		return DispatchResult{}, err
	}
	return DispatchResult{Runs: runs, Order: port.order}, nil
}
