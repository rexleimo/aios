package state

import (
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"sync"
)

// InvocationLedger records joins returned by the actual Execution owner. It never
// launches a second process strategy or signals a PID. Permits are process-local
// capabilities: serialized artifacts and copied boolean fields cannot recreate one.
type InvocationLedger struct {
	executor *execution.Executor
	mu       sync.Mutex
	batches  map[string]*invocationBatch
}
type invocationBatch struct {
	active, completed int
	sealed            bool
	cleanupErr        error
}
type ReplayPermit struct {
	ledger   *InvocationLedger
	batch    *invocationBatch
	artifact string
}
type OwnedCleanupPort interface {
	OwnedCleanup(context.Context, string) (*ReplayPermit, error)
}

type BoundInvocations struct {
	ledger   *InvocationLedger
	artifact string
}

func (l *InvocationLedger) Bound(artifact string) BoundInvocations {
	return BoundInvocations{ledger: l, artifact: artifact}
}
func (b BoundInvocations) Invoke(ctx context.Context, in execution.InvocationInput) (execution.InvocationResult, error) {
	if b.ledger == nil {
		return execution.InvocationResult{}, errors.New("actual Execution ledger unavailable")
	}
	return b.ledger.Invoke(ctx, b.artifact, in)
}

func NewInvocationLedger(executor *execution.Executor) (*InvocationLedger, error) {
	if executor == nil {
		return nil, errors.New("actual Execution owner is required")
	}
	return &InvocationLedger{executor: executor, batches: map[string]*invocationBatch{}}, nil
}
func (l *InvocationLedger) Invoke(ctx context.Context, artifact string, in execution.InvocationInput) (result execution.InvocationResult, err error) {
	if artifact == "" {
		return result, errors.New("invocation cleanup binding requires an artifact identity")
	}
	l.mu.Lock()
	batch := l.batches[artifact]
	if batch == nil {
		batch = &invocationBatch{}
		l.batches[artifact] = batch
	}
	if batch.sealed {
		l.mu.Unlock()
		return result, errors.New("sealed invocation batch cannot launch more work")
	}
	batch.active++
	l.mu.Unlock()
	var cleanupErr error
	defer func() {
		if problem := recover(); problem != nil {
			err = fmt.Errorf("Execution invocation panic: %v", problem)
			cleanupErr = err
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		batch.active--
		batch.completed++
		batch.cleanupErr = errors.Join(batch.cleanupErr, cleanupErr)
	}()
	result, err = l.executor.Invoke(ctx, in)
	if result.Capture == nil {
		cleanupErr = errors.New("actual owned invocation capture unavailable")
		return result, errors.Join(err, cleanupErr)
	}
	proof := result.Capture.Proof
	clean := proof.State == "exited-clean" || proof.State == "cancelled-clean" || proof.State == "timed-out-clean"
	if !clean || !proof.OwnedTreeGone || !proof.InputJoined || !proof.ReadersJoined || proof.CleanupError != nil {
		cleanupErr = errors.Join(proof.CleanupError, errors.New("actual owned invocation resources not joined"))
		return result, errors.Join(err, cleanupErr)
	}
	cleanupErr = result.Capture.Close()
	return result, errors.Join(err, cleanupErr)
}

// Seal runs only after all invocation call stacks and capture readers have joined.
// It binds the exact in-memory batch once; subsequent launches cannot reopen it.
func (l *InvocationLedger) Seal(ctx context.Context, artifact string) (*ReplayPermit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	batch := l.batches[artifact]
	if batch == nil || batch.active != 0 || batch.completed == 0 {
		return nil, errors.New("owned invocation batch has not joined")
	}
	if batch.cleanupErr != nil {
		return nil, batch.cleanupErr
	}
	batch.sealed = true
	return &ReplayPermit{ledger: l, batch: batch, artifact: artifact}, nil
}
func (l *InvocationLedger) OwnedCleanup(ctx context.Context, artifact string) (*ReplayPermit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	batch := l.batches[artifact]
	if batch == nil || !batch.sealed || batch.active != 0 || batch.completed == 0 || batch.cleanupErr != nil {
		return nil, errors.New("no sealed live-owner cleanup permit for artifact")
	}
	return &ReplayPermit{ledger: l, batch: batch, artifact: artifact}, nil
}
func (p *ReplayPermit) verify(artifact string) error {
	if p == nil || p.ledger == nil || p.batch == nil || p.artifact != artifact {
		return errors.New("invalid live-owner cleanup permit")
	}
	p.ledger.mu.Lock()
	defer p.ledger.mu.Unlock()
	if p.ledger.batches[artifact] != p.batch || !p.batch.sealed || p.batch.active != 0 || p.batch.completed == 0 || p.batch.cleanupErr != nil {
		return errors.New("live-owner cleanup batch not joined")
	}
	return nil
}

// PriorRun remains an observation for old callers. It deliberately has no stored
// PID/creation identity and is never the authority used by GuardReplay.
func (l *InvocationLedger) PriorRun(ctx context.Context, artifact string) (journal.RunProof, error) {
	permit, err := l.OwnedCleanup(ctx, artifact)
	if err != nil {
		return journal.RunProof{}, err
	}
	if err = permit.verify(artifact); err != nil {
		return journal.RunProof{}, err
	}
	return journal.RunProof{Owned: true, TreeGone: true, ReadersJoined: true, InputJoined: true, WaitersJoined: true}, nil
}
