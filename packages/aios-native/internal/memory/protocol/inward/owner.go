// Package inward projects the canonical Memo owner into neighboring native ports.
// It constructs no Store and contains no filesystem or governance policy.
package inward

import (
	"context"
	"fmt"
	"strconv"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/artifacts"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/candidates"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/dream"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/workspace"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/protocol/projection"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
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
func (o *Owner) Collect(ctx context.Context, storage, space string) (j.Value, error) {
	view, err := o.store.ReadSourceEvents(ctx, store.ReadOptions{Storage: storage, Space: space})
	if err != nil {
		return j.Value{}, err
	}
	return canonical(projection.Events(view.Events, true))
}
func (o *Owner) ReadPinned(storage, space string) (string, error) {
	return o.store.ReadPinned(storage, space)
}
func (o *Owner) Append(ctx context.Context, authored j.Value) (j.Value, error) {
	input, err := memo(authored)
	if err != nil {
		return j.Value{}, err
	}
	event, err := o.store.Append(ctx, store.Fields(input))
	if err != nil {
		return j.Value{}, err
	}
	result, err := canonical(projection.Event(event, false))
	if err != nil {
		return j.Value{}, err
	}
	// Source append returns the authored turn object itself, for both storage
	// backends. Persistence serializes its current value, while the public return
	// retains aliases, undefined fields and nonfinite values in that object.
	if turn := authored.Get("turn"); turn.Kind == j.Object || turn.Kind == j.Array {
		result.Set("turn", turn)
	}
	return result, nil
}
func (o *Owner) AppendPinned(ctx context.Context, storage, space, content string) (string, error) {
	return o.store.AppendPinned(ctx, store.PinnedOptions{Storage: storage, Space: space, Content: content})
}
func (o *Owner) EnsureWorkspaceMemorySession(ctx context.Context, space string) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	session, err := workspace.Ensure(o.store, space, workspace.Care)
	if err != nil {
		return j.Value{}, err
	}
	return canonical(session)
}
func (o *Owner) ListMemoryCandidates(ctx context.Context, options j.Value) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	rows, err := o.candidates.ListMetadata(ctx, candidates.Query{Storage: text(options.Get("storage")), Space: text(options.Get("space")), Status: text(options.Get("status")), IncludeText: options.Get("includeText").Truthy()})
	if err != nil {
		return j.Value{}, err
	}
	return canonical(rows)
}
func (o *Owner) ReadCandidateGovernanceReceipts(ctx context.Context, options j.Value) (j.Value, error) {
	rows, err := o.candidates.ReadReceipts(ctx, text(options.Get("candidateId")))
	if err != nil {
		return j.Value{}, err
	}
	return canonical(rows)
}
func (o *Owner) CreateDreamGCSnapshot(ctx context.Context, proposal, now j.Value) (j.Value, error) {
	raw, err := memo(proposal)
	if err != nil {
		return j.Value{}, err
	}
	when, err := memo(now)
	if err != nil {
		return j.Value{}, err
	}
	var snapshot dream.CreatedSnapshot
	err = o.store.WithRootLock(ctx, o.store.CanonicalLockOptions(), func() error {
		var err error
		snapshot, err = dream.CreateGCSnapshot(ctx, o.store, raw, when)
		return err
	})
	if err != nil {
		return j.Value{}, err
	}
	return canonical(snapshot)
}
func (o *Owner) RestoreDreamSnapshot(ctx context.Context, proposalID string) (j.Value, error) {
	var result dream.RestoredSnapshot
	err := o.store.WithRootLock(ctx, o.store.CanonicalLockOptions(), func() error {
		var err error
		result, err = dream.RestoreSnapshot(ctx, o.store, proposalID)
		return err
	})
	if err != nil {
		return j.Value{}, err
	}
	return canonical(result)
}
func (o *Owner) AssertAutomaticMemorySafe(content string) error {
	return safety.AssertSafe(content, safety.Options{Target: "automatic memory"})
}
func text(value j.Value) string {
	if !value.Truthy() {
		return ""
	}
	return value.JSString()
}
func memo(value j.Value) (any, error) {
	switch value.Kind {
	case j.Undefined:
		return text16.Undefined{}, nil
	case j.Null:
		return nil, nil
	case j.Boolean:
		return value.Bool, nil
	case j.Number:
		return value.Num, nil
	case j.String:
		return value.Text, nil
	case j.Array:
		out := make([]any, int(value.Get("length").Num))
		for index := range out {
			v, err := memo(value.Get(strconv.Itoa(index)))
			if err != nil {
				return nil, err
			}
			out[index] = v
		}
		return out, nil
	case j.Object:
		out := text16.Ordered()
		for _, key := range value.Keys() {
			v, err := memo(value.Get(key))
			if err != nil {
				return nil, err
			}
			out.Set(key, v)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported canonical JSON value kind")
	}
}
