// Package fixtures assembles original finite DTOs for canonical domain APIs.
// It contains no replacement planning, admission, execution or cleanup policy.
package fixtures

import (
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type PlanningInput struct {
	Phase     *dag.Phase     `json:"phase"`
	PhaseID   string         `json:"phaseId"`
	Items     []dag.WorkItem `json:"items"`
	Upstream  []string       `json:"upstream"`
	Readiness string         `json:"readiness"`
}
type PlanningResult struct {
	Dispatch       *dag.Dispatch `json:"dispatchPlan,omitempty"`
	Queue          dag.Queue     `json:"workItemQueue"`
	AdmissionError string        `json:"admissionError,omitempty"`
}

func BuildDispatchPlan(raw json.RawMessage) (PlanningResult, error) {
	var in PlanningInput
	if err := text16.Unmarshal(raw, &in); err != nil {
		return PlanningResult{}, err
	}
	if in.Readiness != "" {
		return PlanningResult{}, errors.New("actual canonical preparation/readiness producer required; request readiness is fixture intent only")
	}
	phase := dag.Phase{ID: in.PhaseID, Editable: true, Mode: "sequential", Prefixes: []string{"src"}}
	if phase.ID == "" {
		phase.ID = "i"
	}
	if in.Phase != nil {
		phase = *in.Phase
	}
	plan := dag.Plan{Title: "Original finite dispatch planning", Phases: []dag.Phase{phase}, WorkItems: in.Items}
	dispatch, err := dag.LocalPlan(plan)
	if err != nil {
		return PlanningResult{AdmissionError: err.Error()}, nil
	}
	queue := dispatch.Queue
	if in.Items != nil {
		queue.Entries = dag.BoundedQueue(phase, in.Items, in.Upstream, dispatch.Queue.Max)
		queue.Enabled = len(queue.Entries) > 0
	}
	return PlanningResult{Dispatch: &dispatch, Queue: queue}, nil
}
