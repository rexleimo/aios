package hostfixture

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex/receipt"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Peer struct {
	Root       string
	Client     *rex.Client
	Calls      []j.Value
	Processes  []j.Value
	Assertions []j.Value
	After      func(string, json.RawMessage) error
	Before     func(string, json.RawMessage) error
}
type realState struct{ store *storage.Store }

func (s realState) InspectPlan(ctx context.Context) (workflow.PlanInspection, error) {
	host, err := workflow.Default(s.store.Root, os.Getenv("AIOS_ROOT_DIR"))
	if err != nil {
		return workflow.PlanInspection{}, err
	}
	return host.Inspect(ctx)
}
func (s realState) WithWriter(ctx context.Context, operation workflow.WriterOperation) (err error) {
	return storage.WithAuthority(ctx, s.store, operation)
}
func (s realState) WithPlanWriter(ctx context.Context, operation workflow.WriterOperation) error {
	return storage.WithPlanning(ctx, s.store, operation)
}

func Observed(t *testing.T) (*workflow.Host, *Peer) {
	t.Helper()
	owned := os.Getenv("AIOS_WORKFLOW_OWNED_TEMP")
	root, err := os.MkdirTemp(owned, "authority-")
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(owned, root)
	if owned == "" || err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		t.Fatal("authority fixture is outside nonce-owned Temp")
	}
	client, err := rex.NewClient(rex.Config{Executable: os.Getenv("AIOS_WORKFLOW_REX_RUNTIME"), Args: []string{os.Getenv("AIOS_WORKFLOW_REX_ENTRY")}, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	peer := &Peer{Root: root, Client: client}
	state, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	host, err := workflow.New(workflow.HostConfig{Workspace: workflow.WorkspaceIdentity{Root: root}, State: realState{state}, Rex: peer})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { peer.report(t) })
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
	// 中文注释：原始 transport 不暴露 PID；只记录其同步 Wait 返回事实，不伪造进程身份。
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
	raw, found, err := receipt.Status(ctx, receipt.Config{Runtime: os.Getenv("AIOS_WORKFLOW_REX_RUNTIME"), Entry: os.Getenv("AIOS_WORKFLOW_REX_ENTRY"), Root: peer.Root}, input.WorkItemKey)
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
func (peer *Peer) report(t *testing.T) {
	directory := os.Getenv("AIOS_WORKFLOW_FIXTURE_REPORTS")
	if directory == "" {
		t.Error("fixture observation directory missing")
		return
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Error(err)
		return
	}
	source := []j.Value{}
	for _, relative := range []string{"rex-harness/bin/rex-harness.mjs", "rex-harness/src/index.mjs", "rex-harness/src/standalone/store.mjs", "packages/aios-native/internal/engineering/rex/client.go"} {
		raw, err := os.ReadFile(filepath.Join(os.Getenv("AIOS_ROOT_DIR"), relative))
		if err != nil {
			t.Error(err)
			return
		}
		source = append(source, p.Object("path", relative, "sha256", p.Hash(raw)))
	}
	cleanup := p.Object("allSynchronousPublicCallsReturned", true, "transportChildIdentityObservable", false, "strongDescendantSettlementAccepted", false, "fixtureRemoved", false, "retainedReason", "Process cohort unadmitted; keep authority root and observations")
	report := p.Object("kind", "aios.workflow-owned-authority-observation.v1", "at", p.Now(), "sourceEpochSHA256", os.Getenv("AIOS_WORKFLOW_SOURCE_EPOCH"), "runID", os.Getenv("AIOS_WORKFLOW_RUN_ID"), "test", t.Name(), "fixtureRoot", peer.Root, "sourceBindings", j.Arr(source...), "publicCalls", j.Arr(peer.Calls...), "processes", j.Arr(peer.Processes...), "rawResults", j.Arr(peer.Calls...), "assertions", j.Arr(peer.Assertions...), "realRootTouched", false, "cleanup", cleanup)
	name := p.Hash([]byte(t.Name()))[:12] + "-" + lease.Token() + ".json"
	if err := os.WriteFile(filepath.Join(directory, name), p.Bytes(report, 2), 0600); err != nil {
		t.Error(fmt.Errorf("export authority observation: %w", err))
	}
}
