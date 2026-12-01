// Package operations owns Team's source-bound host operation contracts.
package operations

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Binding struct {
	OK         bool     `json:"ok"`
	Skipped    bool     `json:"skipped,omitempty"`
	WorkItem   string   `json:"workItemKey,omitempty"`
	Prefixes   []string `json:"ownedPathPrefixes,omitempty"`
	Activation string   `json:"activationId,omitempty"`
	Capability string   `json:"capabilityId,omitempty"`
	Provider   string   `json:"providerId,omitempty"`
	Stage      string   `json:"stageId,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}
type PhaseAuthorityPort interface {
	BindPhase(context.Context, string, dag.Plan, dag.Job, dag.Phase) (Binding, error)
}
type LaunchGate struct {
	OK      bool     `json:"ok"`
	Binding *Binding `json:"rexBinding"`
	Reason  string   `json:"reason"`
}

func WorkItemKey(job dag.Job) string {
	for _, ref := range job.Launch.WorkRefs {
		if ref = text16.TrimSpace(ref); ref != "" {
			return ref
		}
	}
	return text16.TrimSpace(job.ID)
}
func RequiresIsolation(job dag.Job, phase dag.Phase) bool {
	if !phase.Editable && !job.Launch.Editable {
		return false
	}
	for _, ref := range job.Launch.WorkRefs {
		if text16.TrimSpace(ref) != "" {
			return true
		}
	}
	return false
}
func EvaluateLaunchGate(ctx context.Context, root string, plan dag.Plan, job dag.Job, phase dag.Phase, port PhaseAuthorityPort) LaunchGate {
	prefixes := dag.OwnedPrefixes(phase, job)
	binding := Binding{Reason: "rex-bind-missing-identity"}
	if port != nil {
		result, err := port.BindPhase(ctx, root, plan, job, phase)
		if err != nil {
			reason := err.Error()
			if reason == "" {
				reason = "rex-bind-failed"
			}
			binding = Binding{Reason: reason}
		} else {
			binding = result
		}
	}
	if RequiresIsolation(job, phase) && len(prefixes) > 0 && root != "" && !binding.OK {
		reason := binding.Reason
		if reason == "" {
			reason = "missing"
		}
		return LaunchGate{false, &binding, "Rex isolation bind failed: " + reason}
	}
	if !binding.OK {
		return LaunchGate{OK: true}
	}
	return LaunchGate{OK: true, Binding: &binding}
}

type observedAuthority struct {
	port PhaseAuthorityPort
	err  error
}

func (a *observedAuthority) BindPhase(ctx context.Context, root string, plan dag.Plan, job dag.Job, phase dag.Phase) (Binding, error) {
	result, err := a.port.BindPhase(ctx, root, plan, job, phase)
	a.err = err
	return result, err
}

// EvaluateLaunchGateWithError preserves the source presentation verdict and the
// original owner error separately. In particular a post-persist publication
// failure must reach the caller with its recovery identity and never be retried.
func EvaluateLaunchGateWithError(ctx context.Context, root string, plan dag.Plan, job dag.Job, phase dag.Phase, port PhaseAuthorityPort) (LaunchGate, error) {
	if port == nil {
		return EvaluateLaunchGate(ctx, root, plan, job, phase, nil), nil
	}
	observed := &observedAuthority{port: port}
	gate := EvaluateLaunchGate(ctx, root, plan, job, phase, observed)
	return gate, observed.err
}
