// Package orchestration binds Team preparation to canonical Workflow and ContextDB.
package orchestration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning"
	pg "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/planning"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/routing"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// PreparationPort is supplied by the source preparation owner. It retains
// learning/preflight policy and actual context delivery, rather than treating an
// absent binding as a ready verdict. It must not activate a replacement workflow.
type PreparationPort interface {
	Prepare(context.Context, application.Options, workflow.PlanInspection) (application.Preparation, error)
	Finalize(context.Context, application.Preparation, []dag.Run, error) (any, error)
}

type Config struct {
	Workflow        *workflow.Host
	Context         *executioncontext.Context
	Preparation     PreparationPort
	Registry        learning.Registry
	ModelClients    routing.ClientRegistry
	Actions         ActionPort
	ContextDelivery ContextPort
	Cleanup         state.CleanupPort
	Entropy         EntropyPort
	Warnings        io.Writer
}

type Host struct {
	config  Config
	started time.Time
}

var _ application.HostPort = (*Host)(nil)
var _ application.EvidencePort = (*Host)(nil)

func New(config Config) (*Host, error) {
	if config.Workflow == nil || config.Context == nil {
		return nil, errors.New("Team preparation requires canonical Workflow and ContextDB owners")
	}
	return &Host{config: config, started: time.Now()}, nil
}

func (h *Host) Prepare(ctx context.Context, options application.Options) (application.Preparation, error) {
	inspection, err := h.config.Workflow.Inspect(ctx)
	if err != nil {
		return application.Preparation{}, err
	}
	if h.config.Preparation != nil {
		return h.config.Preparation.Prepare(ctx, options, inspection)
	}
	return h.prepareDefault(ctx, options, inspection)
}

func (h *Host) Authorize(ctx context.Context, prepared application.Preparation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if prepared.ReleaseBlocked {
		return errors.New("dispatch release health guard is blocked")
	}
	if prepared.Options.Retry {
		if details, ok := prepared.Details.(*preparationState); ok && details.replayArtifact != "" {
			if err := state.GuardReplay(ctx, h.config.Cleanup, details.replayArtifact); err != nil {
				return err
			}
		}
	}
	// Phase authority remains operations.PhaseAuthorityPort. A report, catalogue
	// card or application host does not grant a Rex activation or replay permit.
	return nil
}

func (h *Host) BeginExecution(ctx context.Context, prepared application.Preparation) error {
	if details, ok := prepared.Details.(*preparationState); ok && details.context.observed && len(details.context.observation.Packet) > 0 {
		mutation, err := h.config.ContextDelivery.Begin(ctx, details.context.request, details.context.observation)
		if err != nil {
			mutation, _ = p.MarshalJSONValue(map[string]any{"available": false, "reason": err.Error()})
		}
		details.context.mutation = mutation
	}
	return nil
}

func (h *Host) Finalize(ctx context.Context, prepared application.Preparation, runs []dag.Run, runErr error) (any, error) {
	if h.config.Preparation != nil {
		return h.config.Preparation.Finalize(ctx, prepared, runs, runErr)
	}
	if details, ok := prepared.Details.(*preparationState); ok {
		if runErr == nil {
			ok := prepared.RuntimeError == ""
			for _, run := range runs {
				ok = ok && run.Status != "blocked"
			}
			policy := pg.BuildPolicy(details.learn, details.overlay, prepared.Dispatch, runs, prepared.Options.Mode != "none", prepared.RuntimeError, ok)
			prepared.Projection["effectiveDispatchPolicy"] = pg.ReleaseGuard(pg.EffectivePolicy(policy, details.preflight, details.learn), details.preflight)
		}
		return h.finalizeContext(ctx, prepared.Options, details.context), nil
	}
	return prepared.Context, nil
}

func (h *Host) Persist(ctx context.Context, options application.Options, report map[string]any) error {
	if options.Session != "" && report["dispatchRun"] != nil {
		if err := h.config.Context.Open(); err != nil {
			return err
		}
	}
	return (bindings.DispatchEvidence{Data: h.config.Context.Data, Started: h.started}).Persist(ctx, options, report)
}

func (h *Host) Close() error { return h.config.Context.Close() }
func (h *Host) Warn(_ context.Context, message string) error {
	if h.config.Warnings == nil {
		return nil
	}
	_, err := fmt.Fprintln(h.config.Warnings, message)
	return err
}
