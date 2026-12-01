package sdkbridge

import (
	"context"
	"encoding/json"
	"errors"
	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex/receipt"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
	"syscall"
)

type descriptor struct {
	Kind, Root, Mode, Once, Observations, NestedResult string
	Nested                                             json.RawMessage
}
type publicRex struct {
	client *rex.Client
	config receipt.Config
}

func (r publicRex) Call(ctx context.Context, operation string, params json.RawMessage) (json.RawMessage, error) {
	return r.client.Call(ctx, operation, params)
}
func (r publicRex) WorkItemStatus(ctx context.Context, input workflow.WorkItemSelector) (workflow.RexLookup, error) {
	raw, found, err := receipt.Status(ctx, r.config, input.WorkItemKey)
	return workflow.RexLookup{Found: found, Presented: raw}, err
}

type state struct {
	baseline, host *workflow.Host
	store          *storage.Store
	spec           descriptor
}

func newHost(root, installation string) (*workflow.Host, error) {
	baseline, err := workflow.Default(root, installation)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(os.Getenv("WORKFLOW_TEST_PORT_DESCRIPTOR"))
	if err != nil {
		return nil, err
	}
	var spec descriptor
	if err = json.Unmarshal(raw, &spec); err != nil {
		return nil, err
	}
	if spec.Kind != "workflow-owned-public-sdk-port.v1" || spec.Root != root || filepath.Dir(spec.Once) != root || filepath.Dir(spec.NestedResult) != root || filepath.Dir(spec.Observations) != root {
		return nil, errors.New("Owned test IO descriptor mismatch")
	}
	if spec.Mode != "mirror-eio" && spec.Mode != "nested-writer" {
		return nil, errors.New("Unknown typed test IO scenario")
	}
	store, err := storage.New(root)
	if err != nil {
		return nil, err
	}
	runtime, entry := os.Getenv("AIOS_REX_RUNTIME"), filepath.Join(installation, "rex-harness/bin/rex-harness.mjs")
	client, err := rex.NewClient(rex.Config{Executable: runtime, Args: []string{entry}, Root: root, PublicErrors: true})
	if err != nil {
		return nil, err
	}
	adapter := &state{baseline: baseline, store: store, spec: spec}
	host, err := workflow.New(workflow.HostConfig{Workspace: workflow.WorkspaceIdentity{Root: root}, State: adapter, Rex: publicRex{client, receipt.Config{Runtime: runtime, Entry: entry, Root: root}}})
	adapter.host = host
	return host, err
}
func (s *state) InspectPlan(ctx context.Context) (workflow.PlanInspection, error) {
	return s.baseline.Inspect(ctx)
}
func (s *state) WithWriter(ctx context.Context, run workflow.WriterOperation) error {
	return storage.WithAuthority(ctx, s.store, func(ctx context.Context, session storage.PublicationIO) error {
		return run(ctx, testIO{session, s, ctx})
	})
}
func (s *state) WithPlanWriter(ctx context.Context, run workflow.WriterOperation) error {
	return storage.WithPlanning(ctx, s.store, func(ctx context.Context, session storage.PublicationIO) error {
		return run(ctx, testIO{session, s, ctx})
	})
}

type testIO struct {
	storage.PublicationIO
	state *state
	ctx   context.Context
}

func (s testIO) consume() bool { return os.Remove(s.state.spec.Once) == nil }
func (s testIO) observe(value j.Value) error {
	file, err := os.OpenFile(s.state.spec.Observations, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(append(p.Bytes(value, 0), '\n'))
	return errors.Join(err, file.Close())
}
func (s testIO) PublishPlanImage(value j.Value) error {
	if s.state.spec.Mode == "mirror-eio" && s.consume() {
		fault := &os.PathError{Op: "rename", Path: filepath.Join(s.state.spec.Root, ".aios/planning/active.json"), Err: syscall.EIO}
		if err := s.observe(p.Object("operation", "PublicationIO.PublishPlanImage", "typedErrno", "EIO", "before", value.Get("beforeHash"), "actualHost", true)); err != nil {
			return err
		}
		return fault
	}
	return s.PublicationIO.PublishPlanImage(value)
}
func (s testIO) SaveJournal(id string, value j.Value) error {
	if s.state.spec.Mode == "nested-writer" && p.S(value.Get("operation")) == "hosted-evidence" && p.S(value.Get("phase")) == "prepared" && s.consume() {
		_, err := s.state.host.StoredCapability(s.ctx, "manual", s.state.spec.Nested)
		observed := p.Object("accepted", err == nil)
		if err != nil {
			observed.Set("message", j.Str(err.Error()))
			var code interface{ Code() string }
			if errors.As(err, &code) {
				observed.Set("code", j.Str(code.Code()))
			}
		}
		if writeErr := os.WriteFile(s.state.spec.NestedResult, p.Bytes(observed, 0), 0600); writeErr != nil {
			return writeErr
		}
		if observeErr := s.observe(p.Object("operation", "Host.StoredCapability/manual", "actualHost", true, "nestedResult", observed)); observeErr != nil {
			return observeErr
		}
	}
	return s.PublicationIO.SaveJournal(id, value)
}
