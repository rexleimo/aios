package context

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
)

func (c Candidates) selection(proposal, refs p.Value) (p.Value, p.Value, error) {
	refs, err := c.refs(refs)
	if err != nil {
		return p.Value{}, p.Value{}, err
	}
	if len(refs.Items) == 0 {
		for _, x := range p.List(proposal.Get("candidates")) {
			refs.Items = append(refs.Items, x.Get("ref"))
		}
	}
	if len(refs.Items) == 0 {
		return refs, p.Value{}, fmt.Errorf("context candidate has no selectable refs: %s", p.S(proposal.Get("taskId")))
	}
	selected := p.Arr()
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
func (c Candidates) ensure(refs p.Value, id string) error {
	for _, ref := range refs.Items {
		if !c.readable(p.S(ref)) {
			return fmt.Errorf("selected context candidate is no longer readable: %s", id)
		}
	}
	return nil
}
func (c Candidates) finalize(id string, proposal, state p.Value) (p.Value, error) {
	now := p.Now()
	proposal.Set("status", p.Str("confirmed"))
	proposal.Set("updatedAt", p.Str(now))
	confirmation := proposal.Get("confirmation")
	confirmation.Set("confirmedAt", p.Str(now))
	proposal.Set("confirmation", confirmation)
	if err := c.save(id, proposal); err != nil {
		return p.Value{}, err
	}
	return p.Object("state", state, "proposal", proposal, "progress", p.Progress(state)), nil
}
func (c Candidates) Confirm(ctx context.Context, id string, refs p.Value, by string) (p.Value, error) {
	return c.lock(ctx, id, func() (p.Value, error) {
		proposal, err := c.read(id)
		if err != nil {
			return p.Value{}, err
		}
		if proposal.Nullish() {
			return p.Value{}, fmt.Errorf("context candidate not found: %s", id)
		}
		state := c.Store.Read()
		if state.Nullish() {
			return p.Value{}, fmt.Errorf("no active plan")
		}
		task, err := taskFor(state, id)
		if err != nil {
			return p.Value{}, err
		}
		status := p.S(proposal.Get("status"))
		confirmation := proposal.Get("confirmation")
		confirmationID := p.S(confirmation.Get("confirmationId"))
		if status == "confirmed" {
			if confirmationID != "" && confirmationID == p.S(task.Get("contextCandidateConfirmationId")) {
				return p.Object("state", state, "proposal", proposal, "progress", p.Progress(state)), nil
			}
			return p.Value{}, fmt.Errorf("confirmed context candidate does not match active task: %s", id)
		}
		if !p.Includes("proposed|confirming", status) {
			return p.Value{}, fmt.Errorf("context candidate is not pending confirmation: %s", id)
		}
		var selected p.Value
		if status == "confirming" {
			refs = confirmation.Get("selectedRefs")
			_, selected, err = c.selection(proposal, refs)
			if err != nil {
				return p.Value{}, err
			}
			if confirmationID == "" {
				return p.Value{}, fmt.Errorf("context candidate confirmation is malformed: %s", id)
			}
			if confirmationID == p.S(task.Get("contextCandidateConfirmationId")) {
				return c.finalize(id, proposal, state)
			}
		}
		if p.S(proposal.Get("plan").Get("taskFingerprint")) != fingerprint(state, task, proposal.Get("proposedTargets")) {
			return p.Value{}, fmt.Errorf("stale context candidate for task: %s", id)
		}
		if status == "proposed" {
			refs, selected, err = c.selection(proposal, refs)
			if err != nil {
				return p.Value{}, err
			}
		}
		if err = c.ensure(refs, id); err != nil {
			if status == "confirming" {
				proposal.Set("status", p.Str("proposed"))
				proposal.Set("updatedAt", p.Str(p.Now()))
				next := p.Obj()
				for _, key := range proposal.Keys() {
					if key != "confirmation" {
						next.Set(key, proposal.Get(key))
					}
				}
				if e := c.save(id, next); e != nil {
					return p.Value{}, e
				}
			}
			return p.Value{}, err
		}
		if status == "proposed" {
			now := p.Now()
			confirmationID = "context-confirmation:" + lease.Token()
			proposal.Set("status", p.Str("confirming"))
			proposal.Set("updatedAt", p.Str(now))
			proposal.Set("confirmation", p.Object("confirmationId", confirmationID, "requestedAt", now, "confirmedBy", p.Trim(p.Or(p.Str(by), "human-cli")), "selectedRefs", refs))
			if err = c.save(id, proposal); err != nil {
				return p.Value{}, err
			}
		}
		requirements := p.Arr(p.List(task.Get("contextRequirements"))...)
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
			return p.Value{}, err
		}
		return c.finalize(id, proposal, state)
	})
}
