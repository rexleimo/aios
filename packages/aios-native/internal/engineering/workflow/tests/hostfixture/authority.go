package hostfixture

import (
	"context"
	"encoding/json"
	"testing"

	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex/receipt"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Peer struct {
	Root       string
	RepoRoot   string
	Runtime    string
	Entry      string
	Client     *rex.Client
	Calls      []j.Value
	Processes  []j.Value
	Assertions []j.Value
	After      func(string, json.RawMessage) error
	Before     func(string, json.RawMessage) error
}

type realState struct {
	store    *storage.Store
	repoRoot string
}

func (s realState) InspectPlan(ctx context.Context) (workflow.PlanInspection, error) {
	host, err := workflow.Default(s.store.Root, s.repoRoot)
	if err != nil {
		return workflow.PlanInspection{}, err
	}
	return host.Inspect(ctx)
}

func (s realState) WithWriter(ctx context.Context, operation workflow.WriterOperation) error {
	return storage.WithAuthority(ctx, s.store, operation)
}

func (s realState) WithPlanWriter(ctx context.Context, operation workflow.WriterOperation) error {
	return storage.WithPlanning(ctx, s.store, operation)
}

func Observed(t *testing.T) (*workflow.Host, *Peer) {
	t.Helper()
	root := t.TempDir()
	repoRoot := RepoRoot(t)
	node, entry := RexRuntime(t)
	client, err := rex.NewClient(rex.Config{Executable: node, Args: []string{entry}, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	peer := &Peer{Root: root, RepoRoot: repoRoot, Runtime: node, Entry: entry, Client: client}
	state, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	host, err := workflow.New(workflow.HostConfig{
		Workspace: workflow.WorkspaceIdentity{Root: root},
		State:     realState{store: state, repoRoot: repoRoot},
		Rex:       peer,
	})
	if err != nil {
		t.Fatal(err)
	}
	return host, peer
}

func (peer *Peer) Call(ctx context.Context, operation string, params json.RawMessage) (json.RawMessage, error) {
	if peer.Before != nil {
		if err := peer.Before(operation, params); err != nil {
			peer.Calls = append(peer.Calls, p.Object("operation", operation, "root", peer.Root, "launched", false, "localFailure", err.Error()))
			return nil, err
		}
	}
	raw, err := peer.Client.Call(ctx, operation, params)
	parameters, _ := j.Parse(params)
	result, _ := j.Parse(raw)
	record := p.Object("operation", operation, "root", peer.Root, "params", parameters, "result", result, "joined", true)
	if len(raw) == 0 {
		record.Set("result", p.Of(nil))
	}
	if err != nil {
		record.Set("error", j.Str(err.Error()))
	}
	peer.Calls = append(peer.Calls, record)
	if err == nil && peer.After != nil {
		if afterErr := peer.After(operation, raw); afterErr != nil {
			return nil, afterErr
		}
	}
	return raw, err
}

func (peer *Peer) WorkItemStatus(ctx context.Context, input workflow.WorkItemSelector) (workflow.RexLookup, error) {
	raw, found, err := receipt.Status(ctx, receipt.Config{Runtime: peer.Runtime, Entry: peer.Entry, Root: peer.Root}, input.WorkItemKey)
	result := p.Of(nil)
	if len(raw) > 0 {
		result, _ = j.Parse(raw)
	}
	record := p.Object("argv", []string{"status", "--root", peer.Root, "--work-item", input.WorkItemKey, "--full"}, "root", peer.Root, "result", result, "found", found, "joined", true)
	if err != nil {
		record.Set("error", j.Str(err.Error()))
	}
	peer.Calls = append(peer.Calls, record)
	return workflow.RexLookup{Found: found, Presented: raw}, err
}

func (peer *Peer) Invoke(t *testing.T, operation string, params j.Value) j.Value {
	t.Helper()
	raw, err := peer.Call(context.Background(), operation, p.Bytes(params, 0))
	if err != nil {
		t.Fatal(err)
	}
	value, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func (peer *Peer) Count(operation string) int {
	count := 0
	for _, call := range peer.Calls {
		if p.S(call.Get("operation")) == operation {
			count++
		}
	}
	return count
}

func (peer *Peer) Assert(t *testing.T, id string, condition bool, observed j.Value) {
	t.Helper()
	peer.Assertions = append(peer.Assertions, p.Object("id", id, "passed", condition, "observed", observed))
	if !condition {
		t.Fatalf("%s: %s", id, p.Bytes(observed, 0))
	}
}
