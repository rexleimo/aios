package projection

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func (e Engine) publish(journal j.Value) (_ j.Value, err error) {
	defer func() {
		if err != nil {
			err = &PublicationError{TransactionID: p.S(journal.Get("transactionId")), Cause: err}
		}
	}()
	if p.S(journal.Get("operation")) == "hosted-start" {
		workflow := journal.Get("candidate")
		result, err := e.project(p.Object("workflow", workflow, "command", workflow.Get("currentCommand"), "outcome", "started", "stateRoot", e.State.Path(".rex-harness")), workflow.Get("request"))
		if err != nil {
			return j.Value{}, err
		}
		journal.Set("phase", j.Str("projected"))
		if err = e.State.SaveJournal(p.S(journal.Get("transactionId")), journal); err != nil {
			return j.Value{}, err
		}
		return result, nil
	}
	advanced, candidate, artifacts := journal.Get("advanced"), journal.Get("candidate"), journal.Get("artifacts")
	id := p.S(journal.Get("activationId"))
	storeView := p.S(journal.Get("projectionKind")) == "store"
	if !storeView || artifacts.Truthy() {
		if _, err := e.State.Publish(id, "artifacts", artifacts); err != nil {
			return j.Value{}, err
		}
	}
	planEvidence := p.Of(nil)
	if !storeView {
		planEvidence = e.planProjection(&journal)
	}
	terminal := p.Includes("completed|replan", p.S(advanced.Get("outcome")))
	activation, command := candidate.Get("currentActivation"), candidate.Get("currentCommand")
	if terminal {
		activation = advanced.Get("completedActivation")
		command = p.Of(nil)
	}
	next := p.Of(nil)
	if p.S(advanced.Get("outcome")) == "completed" && !candidate.Get("currentActivation").Nullish() {
		next = p.Object("decision", p.Or(advanced.Get("nextCapability").Get("decision"), nil), "activation", candidate.Get("currentActivation"), "command", candidate.Get("currentCommand"), "promotion", j.First(advanced.Get("nextCapability").Get("promotion"), candidate.Get("promotion"), p.Of(nil)))
	}
	result := p.Object("schemaVersion", 1, "kind", "aios.rex-capability-result.v1", "activationId", id, "outcome", advanced.Get("outcome"), "activation", activation, "missingEvidence", advanced.Get("missingEvidence"), "command", command, "artifacts", artifacts, "nextCapability", next, "planEvidence", planEvidence)
	if storeView {
		result = p.Object("outcome", advanced.Get("outcome"), "activation", activation, "command", command, "missingEvidence", advanced.Get("missingEvidence"), "artifacts", artifacts, "nextCapability", next, "workflow", candidate)
	}
	journal.Set("phase", j.Str("projected"))
	if p.S(planEvidence.Get("status")) == "failed" {
		journal.Set("phase", j.Str("projection-pending"))
	}
	journal.Set("result", result)
	if err := e.State.SaveJournal(p.S(journal.Get("transactionId")), journal); err != nil {
		return j.Value{}, err
	}
	return result, nil
}
func (e Engine) Recover(ctx context.Context, id string) (j.Value, error) {
	return e.locked(ctx, func() (j.Value, error) {
		journal, err := e.State.Journal(id)
		if err != nil {
			return j.Value{}, err
		}
		if p.S(journal.Get("kind")) != "aios.workflow-host.transaction.v1" || !journal.Get("childJoined").Bool {
			return j.Value{}, fmt.Errorf("workflow publication has an unjoined or uncertain child; recovery cannot mutate authority")
		}
		presented, err := e.Call(ctx, "workflow.read", p.Object("workflowActivationId", journal.Get("workflowActivationId")))
		if err != nil {
			return j.Value{}, err
		}
		actual := presented.Get("workflow")
		if p.Equal(actual, journal.Get("candidate")) {
			indexed, found, err := e.Lookup(ctx, p.S(journal.Get("workItemKey")))
			if err != nil {
				return j.Value{}, err
			}
			if found && !p.Equal(indexed.Get("workflow"), actual) {
				return j.Value{}, fmt.Errorf("external Rex work-item index conflicts with prepared authority")
			}
			if !found {
				if _, err = e.Call(ctx, "workflow.persist", p.Object("workflow", actual)); err != nil {
					return j.Value{}, err
				}
			}
			if err = e.observe(ctx, journal); err != nil {
				return j.Value{}, err
			}
			return e.publish(journal)
		}
		if p.Equal(actual, journal.Get("before")) {
			if _, err = e.Call(ctx, "workflow.persist", p.Object("workflow", journal.Get("candidate"))); err != nil {
				return j.Value{}, err
			}
			if err = e.observe(ctx, journal); err != nil {
				return j.Value{}, err
			}
			return e.publish(journal)
		}
		return j.Value{}, fmt.Errorf("authoritative workflow differs from prepared before/candidate; recovery refused")
	})
}
