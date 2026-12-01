package scenario

import (
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
)

func (b Bindings) replay(ctx context.Context, fixture PreparedCase) (any, error) {
	if fixture.RequireCleanup {
		if err := state.GuardReplay(ctx, b.Cleanup, fixture.CleanupArtifact); err != nil {
			return map[string]any{"replayAdmitted": false, "cleanupError": err.Error()}, nil
		}
	}
	plan, err := j.Parse(fixture.ReplayPlan)
	if err != nil {
		return nil, err
	}
	replay, err := j.Parse(fixture.ReplayDocument)
	if fixture.ReplayDirectory != "" {
		replay, err = state.LoadReplayDocument(fixture.ReplayDirectory, fixture.ReplayRelative)
	}
	if err != nil {
		return nil, err
	}
	return state.ApplyReplayDocument(plan, replay)
}

type faultWriter struct {
	writes      int
	failRewrite bool
	observe     func(string, string) error
}

func (w *faultWriter) Write(file string, value any) error {
	w.writes++
	if w.failRewrite && w.writes == 2 {
		return errors.New("finite fixture fault before actual artifact rewrite")
	}
	if err := (state.FileEvidenceWriter{}).Write(file, value); err != nil {
		return err
	}
	if w.observe != nil {
		kind := "artifact"
		if w.writes > 1 {
			kind = "rewrite"
		}
		return w.observe(kind, file)
	}
	return nil
}

func (b Bindings) persist(ctx context.Context, request Request, fixture PreparedCase, setup Setup) (any, error) {
	if fixture.EvidenceReport == nil {
		return nil, errors.New("finite dispatch report fixture is absent")
	}
	if b.Application.Context == nil {
		return nil, errors.New("canonical execution ContextDB owner unavailable")
	}
	if err := b.Application.Context.Open(); err != nil {
		return nil, err
	}
	writer := &faultWriter{failRewrite: fixture.FaultBeforeRewrite}
	effect := func(kind string, fields map[string]any) error {
		fields["kind"] = kind
		fields["scenarioId"] = request.ScenarioID
		fields["op"] = request.Op
		return observerCall(ctx, setup, "/effect", fields)
	}
	writer.observe = func(kind, file string) error {
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return effect(kind, map[string]any{"file": file, "sha256": Digest(raw)})
	}
	owner := bindings.DispatchEvidence{Data: b.Application.Context.Data, Writer: writer,
		AfterEvent: func(ctx context.Context, row contextdb.Record) error {
			return effect("event", map[string]any{"row": row, "session": fixture.Session})
		},
		AfterCheckpoint: func(ctx context.Context, row contextdb.Record) error {
			return effect("checkpoint", map[string]any{"row": row, "session": fixture.Session})
		},
	}
	if err := owner.Persist(ctx, application.Options{Session: fixture.Session}, fixture.EvidenceReport); err != nil {
		return nil, err
	}
	return fixture.EvidenceReport["dispatchEvidence"], nil
}
