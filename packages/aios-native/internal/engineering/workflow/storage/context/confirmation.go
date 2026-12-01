package context

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func (c Candidates) selection(proposal, refs j.Value) (j.Value, j.Value, error) {
	refs, err := c.refs(refs)
	if err != nil {
		return j.Value{}, j.Value{}, err
	}
	if len(refs.Items) == 0 {
		for _, x := range p.List(proposal.Get("candidates")) {
			refs.Items = append(refs.Items, x.Get("ref"))
		}
	}
	if len(refs.Items) == 0 {
		return refs, j.Value{}, fmt.Errorf("context candidate has no selectable refs: %s", p.S(proposal.Get("taskId")))
	}
	selected := j.Arr()
	for _, ref := range refs.Items {
		found := false
		for _, candidate := range p.List(proposal.Get("candidates")) {
			if p.S(candidate.Get("ref")) == ref.Text {
				selected.Items = append(selected.Items, candidate)
				found = true
				break
			}
		}
		if !found {
			return refs, selected, fmt.Errorf("selected context ref is not part of the current candidate")
		}
	}
	return refs, selected, nil
}
func (c Candidates) ensure(refs j.Value, id string) error {
	for _, ref := range refs.Items {
		if !c.readable(p.S(ref)) {
			return fmt.Errorf("selected context candidate is no longer readable: %s", id)
		}
	}
	return nil
}
func (c Candidates) finalize(id string, proposal, state j.Value) (j.Value, error) {
	now := p.Now()
	proposal.Set("status", j.Str("confirmed"))
	proposal.Set("updatedAt", j.Str(now))
	confirmation := proposal.Get("confirmation")
	confirmation.Set("confirmedAt", j.Str(now))
	proposal.Set("confirmation", confirmation)
	if err := c.save(id, proposal); err != nil {
		return j.Value{}, err
	}
	return p.Object("state", state, "proposal", proposal, "progress", p.Progress(state)), nil
}
func (c Candidates) Confirm(ctx context.Context, id string, refs j.Value, by string) (j.Value, error) {
	return c.lock(ctx, id, func() (j.Value, error) {
		proposal, err := c.read(id)
		if err != nil {
			return j.Value{}, err
		}
		if proposal.Nullish() {
			return j.Value{}, fmt.Errorf("context candidate not found: %s", id)
		}
		state := c.Store.Read()
		if state.Nullish() {
			return j.Value{}, fmt.Errorf("no active plan")
		}
		task, err := taskFor(state, id)
		if err != nil {
			return j.Value{}, err
		}
		status := p.S(proposal.Get("status"))
		confirmation := proposal.Get("confirmation")
		confirmationID := p.S(confirmation.Get("confirmationId"))
		if status == "confirmed" {
			if confirmationID != "" && confirmationID == p.S(task.Get("contextCandidateConfirmationId")) {
				return p.Object("state", state, "proposal", proposal, "progress", p.Progress(state)), nil
			}
			return j.Value{}, fmt.Errorf("confirmed context candidate does not match active task: %s", id)
		}
		if !p.Includes("proposed|confirming", status) {
			return j.Value{}, fmt.Errorf("context candidate is not pending confirmation: %s", id)
		}
		var selected j.Value
		if status == "confirming" {
			refs = confirmation.Get("selectedRefs")
			_, selected, err = c.selection(proposal, refs)
			if err != nil {
				return j.Value{}, err
			}
			if confirmationID == "" {
				return j.Value{}, fmt.Errorf("context candidate confirmation is malformed: %s", id)
			}
			if confirmationID == p.S(task.Get("contextCandidateConfirmationId")) {
				return c.finalize(id, proposal, state)
			}
		}
		if p.S(proposal.Get("plan").Get("taskFingerprint")) != fingerprint(state, task, proposal.Get("proposedTargets")) {
			return j.Value{}, fmt.Errorf("stale context candidate for task: %s", id)
		}
		if status == "proposed" {
			refs, selected, err = c.selection(proposal, refs)
			if err != nil {
				return j.Value{}, err
			}
		}
		if err = c.ensure(refs, id); err != nil {
			if status == "confirming" {
				proposal.Set("status", j.Str("proposed"))
				proposal.Set("updatedAt", j.Str(p.Now()))
				next := j.Obj()
				for _, key := range proposal.Keys() {
					if key != "confirmation" {
						next.Set(key, proposal.Get(key))
					}
				}
				if e := c.save(id, next); e != nil {
					return j.Value{}, e
				}
			}
			return j.Value{}, err
		}
		if status == "proposed" {
			now := p.Now()
			confirmationID = "context-confirmation:" + lease.Token()
			proposal.Set("status", j.Str("confirming"))
			proposal.Set("updatedAt", j.Str(now))
			proposal.Set("confirmation", p.Object("confirmationId", confirmationID, "requestedAt", now, "confirmedBy", p.Trim(p.Or(j.Str(by), "human-cli")), "selectedRefs", refs))
			if err = c.save(id, proposal); err != nil {
				return j.Value{}, err
			}
		}
		requirements := j.Arr(p.List(task.Get("contextRequirements"))...)
		seen := map[string]bool{}
		for _, x := range requirements.Items {
			seen[p.S(x.Get("ref"))] = true
		}
		for _, candidate := range selected.Items {
			ref := p.S(candidate.Get("ref"))
			if !seen[ref] {
				seen[ref] = true
				requirements.Items = append(requirements.Items, p.ContextRequirement(p.Object("ref", ref, "reason", candidate.Get("reason"), "required", true), 0))
			}
		}
		state, err = c.Store.Task(id, p.Object("targets", proposal.Get("proposedTargets"), "contextRequirements", requirements, "contextCandidateConfirmationId", confirmationID))
		if err != nil {
			return j.Value{}, err
		}
		return c.finalize(id, proposal, state)
	})
}
