package planio_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestWriteSessionExpiresAndRetainsExactStagedImages(t *testing.T) {
	root := t.TempDir()
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	var escaped storage.PublicationIO
	err = storage.WithAuthority(context.Background(), store, func(ctx context.Context, session storage.PublicationIO) error {
		escaped = session
		first, e := session.Start(p.Object("title", "Scoped session", "workItemId", "session"))
		if e != nil {
			return e
		}
		raw, e := session.Raw()
		if e != nil {
			return e
		}
		after, _ := j.Parse(p.Bytes(first, 0))
		after.Set("note", j.Str("exact staged image"))
		step := p.Object("before", first, "beforeHash", p.Hash(raw), "after", after, "keyedBefore", session.KeyedSnapshot(first))
		payload := p.Object("transactionId", "session-proof", "before", p.Of(nil), "candidate", p.Object("opaque", true), "phase", "prepared", "planSteps", j.Arr(step))
		if e = session.SaveJournal("session-proof", payload); e != nil {
			return e
		}
		retained, e := session.Journal("session-proof")
		if e != nil {
			return e
		}
		if !p.Equal(retained.Get("planSteps").Items[0], step) {
			t.Fatal("durable transaction did not retain exact after-image")
		}
		if e = session.PublishPlanImage(step); e != nil {
			return e
		}
		active, e := os.ReadFile(filepath.Join(root, ".aios/planning/active.json"))
		if e != nil {
			return e
		}
		keyed, e := os.ReadFile(filepath.Join(root, ".aios/planning/plans/session.json"))
		if e != nil {
			return e
		}
		if string(active) != string(append(p.Bytes(after, 2), '\n')) || string(keyed) != string(active) {
			t.Fatal("active/keyed after-images changed")
		}
		return session.PublishContext("task/identity", p.Object("kind", "aios.planning.context-candidate", "taskId", "task/identity"))
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = escaped.Raw(); !errors.Is(err, storage.ErrSessionClosed) {
		t.Fatalf("escaped read: %v", err)
	}
	if err = escaped.SaveJournal("late", j.Obj()); !errors.Is(err, storage.ErrSessionClosed) {
		t.Fatalf("escaped barrier: %v", err)
	}
	if err = escaped.PublishContext("late", j.Obj()); !errors.Is(err, storage.ErrSessionClosed) {
		t.Fatalf("escaped sidecar: %v", err)
	}
	if _, err = os.Stat(store.ContextPath("late")); !os.IsNotExist(err) {
		t.Fatal("closed session wrote a sidecar")
	}
}

type boundedState struct {
	host     *workflow.Host
	store    *storage.Store
	sessions int
	barriers int
	escaped  workflow.WriteSession
}

func (s *boundedState) InspectPlan(ctx context.Context) (workflow.PlanInspection, error) {
	return s.host.Inspect(ctx)
}

type stoppedBarrier struct {
	workflow.WriteSession
	owner *boundedState
}

func (s stoppedBarrier) SaveJournal(id string, v j.Value) error {
	s.owner.barriers++
	return errors.New("actual staged payload publication refused")
}
func (s *boundedState) WithWriter(ctx context.Context, run workflow.WriterOperation) error {
	s.sessions++
	return storage.WithAuthority(ctx, s.store, func(ctx context.Context, session storage.PublicationIO) error {
		s.escaped = session
		return run(ctx, stoppedBarrier{session, s})
	})
}
func TestHostUsesInjectedSessionBeforeRealAuthorityPersistence(t *testing.T) {
	baseline, peer := fixture.Observed(t)
	store, err := storage.New(peer.Root)
	if err != nil {
		t.Fatal(err)
	}
	state := &boundedState{host: baseline, store: store}
	host, err := workflow.New(workflow.HostConfig{Workspace: workflow.WorkspaceIdentity{Root: peer.Root}, State: state, Rex: peer})
	if err != nil {
		t.Fatal(err)
	}
	_, err = host.EvaluateApply(context.Background(), workflow.AutoGateRequest{Turn: workflow.DeclaredTurn{Message: "Bounded actual authority", ExplicitIntent: workflow.Optional[workflow.Value]{Present: true, Value: []byte(`"grill"`)}}})
	peer.Assert(t, "writer-session-controls-staged-publication", err != nil && state.sessions == 1 && state.barriers == 1 && peer.Count("workflow.start") == 1 && peer.Count("workflow.persist") == 0, p.Object("sessions", state.sessions, "barriers", state.barriers, "persistCalls", peer.Count("workflow.persist")))
	peer.Assert(t, "writer-session-released-on-error", errors.Is(state.escaped.CheckPending(), storage.ErrSessionClosed), j.Obj())
}
