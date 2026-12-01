package projection

import (
	"context"
	"fmt"
	"os"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

// PublicationError preserves the public failure message while exposing the
// retained host transaction to SDK callers that request projection recovery.
type PublicationError struct {
	TransactionID string
	Cause         error
}

func (e *PublicationError) Error() string { return e.Cause.Error() }
func (e *PublicationError) Unwrap() error { return e.Cause }

func (e Engine) observe(ctx context.Context, journal j.Value) error {
	candidate := journal.Get("candidate")
	byID, err := e.Call(ctx, "workflow.read", p.Object("workflowActivationId", candidate.Get("workflowActivationId")))
	if err != nil {
		return err
	}
	if !p.Equal(byID.Get("workflow"), candidate) {
		return fmt.Errorf("external Rex authority does not equal the prepared candidate")
	}
	byKey, found, err := e.Lookup(ctx, p.S(candidate.Get("workItemKey")))
	if err != nil {
		return err
	}
	if !found || !p.Equal(byKey.Get("workflow"), candidate) {
		return fmt.Errorf("external Rex work-item index is not the prepared candidate")
	}
	return nil
}
func (e Engine) persist(ctx context.Context, operation string, before, candidate, extra j.Value) (_ j.Value, err error) {
	id := lease.Token()
	identity, alive, err := lease.Identity(os.Getpid())
	if err != nil || !alive {
		return j.Value{}, fmt.Errorf("workflow publisher identity unavailable")
	}
	journal := p.Object("schemaVersion", 1, "kind", "aios.workflow-host.transaction.v1", "operation", operation, "transactionId", id, "phase", "prepared", "workItemKey", candidate.Get("workItemKey"), "workflowActivationId", candidate.Get("workflowActivationId"), "before", before, "candidate", candidate, "childJoined", true, "child", p.Object("state", "not-started"), "publisher", p.Object("pid", os.Getpid(), "creationIdentity", identity, "nonce", lease.Token()), "createdAt", p.Now())
	for _, key := range extra.Keys() {
		journal.Set(key, extra.Get(key))
	}
	if err = e.State.SaveJournal(id, journal); err != nil {
		return j.Value{}, err
	}
	defer func() {
		if err != nil {
			err = &PublicationError{TransactionID: id, Cause: err}
		}
	}()
	journal.Set("phase", j.Str("persist-issued"))
	journal.Set("childJoined", j.Bool(false))
	journal.Set("child", p.Object("state", "spawning"))
	if err = e.State.SaveJournal(id, journal); err != nil {
		return j.Value{}, err
	}
	_, persistErr := e.Call(ctx, "workflow.persist", p.Object("workflow", candidate))
	journal.Set("childJoined", j.Bool(true))
	journal.Set("child", p.Object("state", "exited"))
	if err = e.State.SaveJournal(id, journal); err != nil {
		return j.Value{}, err
	}
	if persistErr != nil {
		return j.Value{}, persistErr
	}
	if err = e.observe(ctx, journal); err != nil {
		return j.Value{}, err
	}
	journal.Set("phase", j.Str("committed"))
	journal.Set("observedAuthorityHash", j.Str(p.Hash(p.Bytes(candidate, 0))))
	if err = e.State.SaveJournal(id, journal); err != nil {
		return j.Value{}, err
	}
	return journal, nil
}
