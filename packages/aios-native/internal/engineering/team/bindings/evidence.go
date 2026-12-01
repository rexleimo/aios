package bindings

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state/dispatch"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// DispatchEvidence binds the application to the existing ContextDB store.
// It retains the report's returned persistence result, including partial writes.
type DispatchEvidence struct {
	Data    *store.Store
	Now     func() time.Time
	Started time.Time
	Writer  state.EvidenceWriter
	// Optional observation callbacks run after the canonical write has returned.
	// They observe committed rows; they never replace storage or choose policy.
	AfterEvent      func(context.Context, contextdb.Record) error
	AfterCheckpoint func(context.Context, contextdb.Record) error
}

var _ application.EvidencePort = DispatchEvidence{}

func (e DispatchEvidence) Persist(ctx context.Context, o application.Options, report map[string]any) error {
	raw, err := text16.Marshal(report)
	if err != nil {
		return err
	}
	value, err := j.Parse(raw)
	if err != nil {
		return err
	}
	now := time.Now()
	if e.Now != nil {
		now = e.Now()
	}
	in := dispatch.Input{Session: o.Session, Report: value, Now: now}
	if !e.Started.IsZero() {
		in.ElapsedMS = float64(now.Sub(e.Started).Milliseconds())
	}
	run := value.Get("dispatchRun")
	mode := dispatch.Mode(run)
	eligible := run.Truthy() && (mode == "dry-run" || mode == "live") && (mode != "live" || run.Get("jobRuns").Kind == j.Array && len(run.Get("jobRuns").Items) > 0) && o.Session != ""
	if eligible {
		if e.Data == nil {
			return errors.New("canonical ContextDB dispatch evidence binding unavailable")
		}
		in.AbsoluteArtifact = filepath.Join(e.Data.SessionPaths(o.Session).Dir, "artifacts", "dispatch-run-"+dispatch.Stamp(now)+".json")
		relative, err := filepath.Rel(e.Data.WorkspaceRoot, in.AbsoluteArtifact)
		if err != nil {
			return err
		}
		in.Artifact = filepath.ToSlash(relative)
	}
	input, err := dispatch.Build(in)
	if err != nil {
		return err
	}
	result, err := state.PersistEvidence(ctx, input, e, e.Writer)
	if err != nil {
		return err
	}
	report["dispatchEvidence"] = result
	return nil
}
func (e DispatchEvidence) Event(ctx context.Context, input map[string]any) (int, error) {
	if e.Data == nil {
		return 0, errors.New("canonical ContextDB event binding unavailable")
	}
	row, err := e.Data.AppendEvent(ctx, contextdb.Record(input))
	if err != nil {
		return 0, err
	}
	if e.AfterEvent != nil {
		if err := e.AfterEvent(ctx, row); err != nil {
			return 0, err
		}
	}
	return sequence(row)
}
func (e DispatchEvidence) Checkpoint(ctx context.Context, input map[string]any) (int, error) {
	if e.Data == nil {
		return 0, errors.New("canonical ContextDB checkpoint binding unavailable")
	}
	row, err := e.Data.WriteCheckpoint(ctx, contextdb.Record(input))
	if err != nil {
		return 0, err
	}
	if e.AfterCheckpoint != nil {
		if err := e.AfterCheckpoint(ctx, row); err != nil {
			return 0, err
		}
	}
	return sequence(row)
}
func sequence(row contextdb.Record) (int, error) {
	switch n := row["seq"].(type) {
	case int:
		return n, nil
	case int64:
		return int(n), nil
	case float64:
		return int(n), nil
	}
	return 0, fmt.Errorf("canonical ContextDB sequence unavailable: %T", row["seq"])
}
