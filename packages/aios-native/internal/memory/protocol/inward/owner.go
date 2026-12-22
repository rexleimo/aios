// Package inward projects the canonical Memo owner into neighboring native ports.
// It constructs no Store and contains no filesystem or governance policy.
package inward

import (
	"context"
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/artifacts"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/candidates"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/dream"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/workspace"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/protocol/projection"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

type Owner struct {
	store      *store.Store
	candidates *candidates.Service
	evolution  *artifacts.Evolution
}

func New(canonical *store.Store) (*Owner, error) {
	return NewWithEvolution(canonical, nil)
}

// NewWithEvolution receives Learning's validator/evaluator as a finite typed
// operation. Memo never imports Learning or implements verdict decision policy.
func NewWithEvolution(canonical *store.Store, prepare artifacts.PrepareVerdict) (*Owner, error) {
	if canonical == nil {
		return nil, fmt.Errorf("canonical Memo Store is required")
	}
	evolution, err := artifacts.New(canonical, prepare)
	if err != nil {
		return nil, err
	}
	return &Owner{store: canonical, candidates: candidates.New(canonical, canonical), evolution: evolution}, nil
}

func (o *Owner) ActiveStorage() (string, error) { return o.store.ActiveStorage() }

func (o *Owner) Collect(ctx context.Context, storage, space string) (any, error) {
	view, err := o.store.ReadSourceEvents(ctx, store.ReadOptions{Storage: storage, Space: space})
	if err != nil {
		return nil, err
	}
	return canonical(projection.Events(view.Events, true))
}

func (o *Owner) ReadPinned(storage, space string) (string, error) {
	return o.store.ReadPinned(storage, space)
}

func (o *Owner) Append(ctx context.Context, authored map[string]any) (map[string]any, error) {
	event, err := o.store.Append(ctx, store.Fields(authored))
	if err != nil {
		return nil, err
	}
	result := projection.Event(event, false)
	if turn, ok := authored["turn"]; ok && turn != nil {
		result["turn"] = turn
	}
	return result, nil
}

func (o *Owner) AppendPinned(ctx context.Context, storage, space, content string) (string, error) {
	return o.store.AppendPinned(ctx, store.PinnedOptions{Storage: storage, Space: space, Content: content})
}

func (o *Owner) EnsureWorkspaceMemorySession(ctx context.Context, space string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	session, err := workspace.Ensure(o.store, space, workspace.Care)
	if err != nil {
		return nil, err
	}
	return canonical(session)
}

func (o *Owner) ListMemoryCandidates(ctx context.Context, options map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	includeText, _ := options["includeText"].(bool)
	rows, err := o.candidates.ListMetadata(ctx, candidates.Query{
		Storage:     text(options["storage"]),
		Space:       text(options["space"]),
		Status:      text(options["status"]),
		IncludeText: includeText,
	})
	if err != nil {
		return nil, err
	}
	return canonical(rows)
}

func (o *Owner) ReadCandidateGovernanceReceipts(ctx context.Context, options map[string]any) (any, error) {
	rows, err := o.candidates.ReadReceipts(ctx, text(options["candidateId"]))
	if err != nil {
		return nil, err
	}
	return canonical(rows)
}

func (o *Owner) CreateDreamGCSnapshot(ctx context.Context, proposal, now any) (any, error) {
	var snapshot dream.CreatedSnapshot
	err := o.store.WithRootLock(ctx, o.store.CanonicalLockOptions(), func() error {
		var err error
		snapshot, err = dream.CreateGCSnapshot(ctx, o.store, proposal, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return canonical(snapshot)
}

func (o *Owner) RestoreDreamSnapshot(ctx context.Context, proposalID string) (any, error) {
	var result dream.RestoredSnapshot
	err := o.store.WithRootLock(ctx, o.store.CanonicalLockOptions(), func() error {
		var err error
		result, err = dream.RestoreSnapshot(ctx, o.store, proposalID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return canonical(result)
}

func (o *Owner) AssertAutomaticMemorySafe(content string) error {
	_, err := safety.SanitizeIngress(content, safety.Options{Target: "automatic memory"})
	return err
}

func text(value any) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	return fmt.Sprint(value)
}
