package projection

import (
	"errors"
	"fmt"
	"strings"
	"syscall"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func matchesPlan(active p.Value, key string) bool {
	return !active.Nullish() && (p.S(active.Get("relativePath")) == key || active.Get("workItemId").Truthy() && p.S(active.Get("workItemId")) == key)
}
func (e Engine) planProjection(journal *p.Value) p.Value {
	key, id := p.S(journal.Get("workItemKey")), p.S(journal.Get("activationId"))
	active := e.State.Read()
	if !matchesPlan(active, key) {
		return p.Object("matched", false, "status", "not-matched", "recorded", p.Arr(), "error", nil)
	}
	fail := func(recorded p.Value, err error) p.Value {
		code := "ERR_REX_PLAN_EVIDENCE_SYNC"
		var coded interface{ Code() string }
		if errors.As(err, &coded) {
			code = coded.Code()
		} else if errors.Is(err, syscall.EIO) {
			code = "EIO"
		}
		return p.Object("matched", true, "status", "failed", "recorded", recorded, "error", p.Object("code", code, "message", err.Error()))
	}
	steps := journal.Get("planWrites")
	if steps.Kind == p.Missing {
		steps = p.Arr()
		seen := map[string]bool{}
		for _, x := range p.List(active.Get("evidence")) {
			seen[p.S(x.Get("value"))] = true
		}
		previous := active
		beforeRaw, readErr := e.State.Raw()
		if readErr != nil {
			return fail(p.Arr(), readErr)
		}
		beforeHash := p.Hash(beforeRaw)
		keyed := e.State.KeyedSnapshot(active)
		for _, item := range p.List(journal.Get("evidence")) {
			refs := []string{}
			for _, ref := range p.List(item.Get("refs")) {
				refs = append(refs, ref.String())
			}
			value := "rex:" + id + ":" + p.S(item.Get("kind")) + " -> " + strings.Join(refs, ", ")
			if seen[value] {
				continue
			}
			seen[value] = true
			after, err := p.Parse(p.Bytes(previous, 0))
			if err != nil {
				return fail(p.Arr(), err)
			}
			evidence := p.Arr(p.List(after.Get("evidence"))...)
			evidence.Items = append(evidence.Items, p.NormalizeEvidence(p.Object("kind", "note", "value", value)))
			after.Set("evidence", evidence)
			after.Set("updatedAt", p.Str(p.Now()))
			after = p.NormalizeWrite(after)
			steps.Items = append(steps.Items, p.Object("before", previous, "beforeHash", beforeHash, "after", after, "keyedBefore", keyed, "value", value))
			previous = after
			beforeHash = p.Hash(append(p.Bytes(after, 2), '\n'))
			if after.Get("workItemId").Truthy() {
				keyed = p.Object("state", "file", "hash", p.Hash(append(p.Bytes(after, 2), '\n')))
			}
		}
		journal.Set("planWrites", steps)
		journal.Set("planStep", p.Num(0))
		if err := e.State.SaveJournal(p.S(journal.Get("transactionId")), *journal); err != nil {
			return fail(p.Arr(), err)
		}
	}
	recorded := p.Arr()
	index := int(journal.Get("planStep").Num)
	if index < 0 || index > len(steps.Items) {
		return fail(recorded, fmt.Errorf("invalid plan projection barrier"))
	}
	for ; index < len(steps.Items); index++ {
		step := steps.Items[index]
		if err := e.State.PublishPlanImage(step); err != nil {
			return fail(recorded, err)
		}
		recorded.Items = append(recorded.Items, step.Get("value"))
		journal.Set("planStep", p.Num(float64(index+1)))
		if err := e.State.SaveJournal(p.S(journal.Get("transactionId")), *journal); err != nil {
			return fail(recorded, err)
		}
	}
	return p.Object("matched", true, "status", "synced", "recorded", recorded, "error", nil)
}
