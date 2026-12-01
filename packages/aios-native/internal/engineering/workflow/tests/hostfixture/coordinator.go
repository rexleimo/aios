package hostfixture

import (
	"context"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"testing"
)

// Coordinator is a test-only decorator of the existing scoped public IO port.
// Every unblocked operation delegates to the real storage implementation.
type Coordinator struct {
	Baseline *workflow.Host
	Store    *storage.Store
	Before   func(string, j.Value) error
	After    func(string, j.Value) error
}

func Coordinated(t *testing.T) (*workflow.Host, *Peer, *Coordinator) {
	t.Helper()
	baseline, peer := Observed(t)
	store, err := storage.New(peer.Root)
	if err != nil {
		t.Fatal(err)
	}
	state := &Coordinator{Baseline: baseline, Store: store}
	host, err := workflow.New(workflow.HostConfig{Workspace: workflow.WorkspaceIdentity{Root: peer.Root}, State: state, Rex: peer})
	if err != nil {
		t.Fatal(err)
	}
	return host, peer, state
}
func (s *Coordinator) InspectPlan(ctx context.Context) (workflow.PlanInspection, error) {
	return s.Baseline.Inspect(ctx)
}
func (s *Coordinator) WithWriter(ctx context.Context, run workflow.WriterOperation) error {
	return storage.WithAuthority(ctx, s.Store, func(ctx context.Context, io storage.PublicationIO) error { return run(ctx, coordinatedIO{io, s}) })
}
func (s *Coordinator) WithPlanWriter(ctx context.Context, run workflow.WriterOperation) error {
	return storage.WithPlanning(ctx, s.Store, func(ctx context.Context, io storage.PublicationIO) error { return run(ctx, coordinatedIO{io, s}) })
}

type coordinatedIO struct {
	storage.PublicationIO
	owner *Coordinator
}

func (s coordinatedIO) call(op string, value j.Value, run func() error) error {
	if s.owner.Before != nil {
		if err := s.owner.Before(op, value); err != nil {
			return err
		}
	}
	if err := run(); err != nil {
		return err
	}
	if s.owner.After != nil {
		return s.owner.After(op, value)
	}
	return nil
}
func (s coordinatedIO) SaveJournal(id string, value j.Value) error {
	return s.call("SaveJournal", value, func() error { return s.PublicationIO.SaveJournal(id, value) })
}
func (s coordinatedIO) PublishPlanImage(value j.Value) error {
	return s.call("PublishPlanImage", value, func() error { return s.PublicationIO.PublishPlanImage(value) })
}
func (s coordinatedIO) PublishContext(id string, value j.Value) error {
	return s.call("PublishContext", value, func() error { return s.PublicationIO.PublishContext(id, value) })
}
func (s coordinatedIO) Task(id string, value j.Value) (out j.Value, err error) {
	err = s.call("Task", value, func() error { var e error; out, e = s.PublicationIO.Task(id, value); return e })
	return
}
func (s coordinatedIO) Publish(id, kind string, value j.Value) (out string, err error) {
	err = s.call("Publish:"+kind, value, func() error { var e error; out, e = s.PublicationIO.Publish(id, kind, value); return e })
	return
}
