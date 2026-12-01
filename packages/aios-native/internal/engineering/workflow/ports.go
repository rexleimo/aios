package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex/receipt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/projection"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/catalogue"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Text = text16.String
type Value = json.RawMessage
type Object = json.RawMessage
type Array = json.RawMessage
type Digest string
type TransactionID string
type PublicationError = projection.PublicationError
type Optional[T any] = policy.Optional[T]
type PlanReadState uint8

const (
	PlanMissing PlanReadState = iota
	PlanValid
	PlanCorrupt
	PlanInaccessible
	PlanUnsupported
)

type DeclaredTurn = policy.DeclaredTurn
type PlanInspection struct {
	State         PlanReadState
	Raw           Optional[Object]
	RawSHA256     Digest
	LegacyView    Optional[Object]
	SourceVersion Optional[Value]
}
type PolicyInput struct {
	Turn          DeclaredTurn
	Plan          PlanInspection
	RexEvaluation Optional[Object]
}
type Decision = json.RawMessage
type WorkspaceIdentity struct {
	Root            string
	CanonicalParent string
}
type WorkItemSelector struct{ WorkItemKey string }
type RexLookup struct {
	Found     bool
	Presented Object
}
type RexPort interface {
	Call(context.Context, string, Object) (Value, error)
	WorkItemStatus(context.Context, WorkItemSelector) (RexLookup, error)
}
type ProviderPort interface {
	Resolve(context.Context, Object) (ExecutableProvider, error)
}
type AgentPreparationPort interface {
	Prepare(context.Context, Object, Text, Text) (ExecutableProvider, error)
}
type AutoGateRequest struct {
	Turn   DeclaredTurn
	Source Text
	DryRun bool
}
type AutoGateView struct {
	Disposition, ExecutionHost, Directive Text
	Command                               Object
	Result                                ApplyResult
}
type PreparedAgent struct {
	Command, Agent   Object
	RoleCard, Prompt Text
}
type AgentPreparationRequest struct {
	Command                        Object
	WorkflowDirective, UserRequest Text
	SourceRoot, EvidenceRoot       string
}
type ProviderOutput struct {
	Command  Object
	Output   Text
	ExitCode int
}
type AgentCatalogueRequest struct{ SourceRoot, EvidenceRoot string }
type RecipeRequest struct {
	AgentCatalogue                        Object
	SourceRoot, EvidenceRoot, GeneratedAt string
	WorkflowID, Task                      Text
}

func BuildAgentCatalogue(ctx context.Context, input AgentCatalogueRequest) (Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, err := catalogue.Build(input.SourceRoot, input.EvidenceRoot)
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}

type ProviderOutcome struct {
	Required, Ingested bool
	Reason             Text
	Result             CapabilityResult
	Ingestion          Object
}
type ExecutableProvider = json.RawMessage
type providerResolver struct{ installation, evidenceRoot string }

func (r providerResolver) Resolve(ctx context.Context, current Object) (ExecutableProvider, error) {
	return r.Prepare(ctx, current, "", "")
}
func (r providerResolver) Prepare(ctx context.Context, current Object, directive, user Text) (ExecutableProvider, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	command, err := j.Parse(current)
	if err != nil {
		return nil, err
	}
	evidenceRoot := r.evidenceRoot
	if evidenceRoot == "" {
		evidenceRoot = r.installation
	}
	value, err := catalogue.Prepare(command, r.installation, evidenceRoot, string(directive), string(user))
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}

type PlanOperationKind string
type PlanOperation struct {
	Kind       PlanOperationKind
	Parameters Object
}
type PlanResult = json.RawMessage
type ApplyResult = json.RawMessage
type CapabilityResult = json.RawMessage
type DeliveryIteration struct {
	DeliveryID Text
	Decision   Object
}
type DeliveryRunner func(context.Context, DeliveryIteration) (Object, error)

func (h *Host) StoredCapability(ctx context.Context, operation Text, input Object) (Object, error) {
	options := decode(input)
	if p.Includes("find|continue", string(operation)) && p.Trim(p.Or(options.Get("workItemKey"), "")) == "" {
		return p.Bytes(p.Of(nil), 0), nil
	}
	var value j.Value
	err := h.config.State.WithWriter(ctx, func(ctx context.Context, session WriteSession) error {
		engine := h.engine(session)
		engine.RecordedAt = p.S(options.Get("recordedAt"))
		var e error
		value, e = engine.Stored(ctx, string(operation), options)
		return e
	})
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}

func (h *Host) ReadDelivery(ctx context.Context, id Text) (Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, err := h.state.ReadDelivery(string(id))
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}
func (h *Host) PersistDelivery(ctx context.Context, id Text, result Object) (Object, error) {
	var value j.Value
	err := h.config.State.WithWriter(ctx, func(ctx context.Context, session WriteSession) error {
		var e error
		raw, e := j.Parse(result)
		if e != nil {
			return e
		}
		value, e = session.SaveDelivery(string(id), raw)
		return e
	})
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}
func (h *Host) StartDelivery(ctx context.Context, id Text, input Object) (Object, error) {
	var value j.Value
	err := h.config.State.WithWriter(ctx, func(ctx context.Context, session WriteSession) error {
		var e error
		raw, e := j.Parse(input)
		if e != nil {
			return e
		}
		value, e = h.engine(session).StartDelivery(ctx, string(id), raw)
		return e
	})
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}
func (h *Host) RunDeliveryIteration(ctx context.Context, id Text, run DeliveryRunner) (Object, error) {
	if run == nil {
		return nil, fmt.Errorf("long-running delivery iteration requires runIteration")
	}
	var value j.Value
	err := h.config.State.WithWriter(ctx, func(ctx context.Context, session WriteSession) error {
		var e error
		value, e = h.engine(session).DeliveryIteration(ctx, string(id), func(ctx context.Context, input j.Value) (j.Value, error) {
			raw, err := run(ctx, DeliveryIteration{DeliveryID: Text(p.S(input.Get("deliveryId"))), Decision: p.Bytes(input.Get("decision"), 0)})
			if err != nil {
				return j.Value{}, err
			}
			return j.Parse(raw)
		})
		return e
	})
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}

type ProjectionResult = json.RawMessage
type ProviderOrigin string

const (
	SkillOrigin  ProviderOrigin = "skill"
	AgentOrigin  ProviderOrigin = "agent"
	ManualOrigin ProviderOrigin = "manual"
)

type ProviderCompletion struct {
	ExpectedCommand Object
	Output          Text
	Origin          ProviderOrigin
	RecordedAt      Text
}
type ApplyInput struct {
	Turn                    DeclaredTurn
	Decision                Decision
	ExpectedPlanFingerprint Digest
	DryRun                  bool
	Source                  Text
}
type StatePort interface {
	InspectPlan(context.Context) (PlanInspection, error)
	WithWriter(context.Context, WriterOperation) error
}
type WriterOperation func(context.Context, WriteSession) error
type WriteSession = storage.PublicationIO
type PlanWriterPort interface {
	WithPlanWriter(context.Context, WriterOperation) error
}

func withPlanWriter(ctx context.Context, state StatePort, run WriterOperation) error {
	writer, ok := state.(PlanWriterPort)
	if !ok {
		return fmt.Errorf("workflow state adapter requires scoped plan writer")
	}
	return writer.WithPlanWriter(ctx, run)
}

type HostConfig struct {
	Workspace WorkspaceIdentity
	State     StatePort
	Rex       RexPort
	Providers ProviderPort
}
type Host struct {
	config HostConfig
	state  *storage.Store
}

func New(config HostConfig) (*Host, error) {
	if config.Workspace.Root == "" || config.State == nil || config.Rex == nil {
		return nil, fmt.Errorf("workflow workspace, state and external Rex port are required")
	}
	state, err := storage.New(config.Workspace.Root)
	if err != nil {
		return nil, err
	}
	return &Host{config: config, state: state}, nil
}

type statePort struct{ store *storage.Store }

func (s statePort) InspectPlan(ctx context.Context) (PlanInspection, error) {
	if err := ctx.Err(); err != nil {
		return PlanInspection{}, err
	}
	raw, err := s.store.Raw()
	v := s.store.Read()
	inspection := PlanInspection{State: PlanMissing, LegacyView: Optional[Object]{Present: true, Null: v.Nullish(), Value: p.Bytes(v, 0)}}
	if err == nil {
		inspection.Raw = Optional[Object]{Present: true, Value: raw}
		inspection.RawSHA256 = Digest(p.Hash(raw))
		inspection.State = PlanValid
		original, parseErr := j.Parse(raw)
		if parseErr != nil || original.Kind != j.Object && original.Kind != j.Array {
			inspection.State = PlanCorrupt
		}
		if p.Has(original, "schemaVersion") {
			inspection.SourceVersion = Optional[Value]{Present: true, Null: original.Get("schemaVersion").Kind == j.Null, Value: p.Bytes(original.Get("schemaVersion"), 0)}
		}
	} else if !os.IsNotExist(err) {
		inspection.State = PlanInaccessible
	}
	return inspection, nil
}
func (s statePort) WithWriter(ctx context.Context, operation WriterOperation) (err error) {
	return storage.WithAuthority(ctx, s.store, operation)
}
func (s statePort) WithPlanWriter(ctx context.Context, operation WriterOperation) error {
	return storage.WithPlanning(ctx, s.store, operation)
}

type externalRex struct{ root, installation, runtime string }

func (r externalRex) config() (rex.Config, receipt.Config, error) {
	runtime := r.runtime
	if runtime == "" {
		var err error
		runtime, err = exec.LookPath("node")
		if err != nil {
			return rex.Config{}, receipt.Config{}, fmt.Errorf("independent Rex Node runtime unavailable: %w", err)
		}
	}
	absolute, err := filepath.Abs(runtime)
	if err != nil {
		return rex.Config{}, receipt.Config{}, err
	}
	bin := filepath.Join(r.installation, "rex-harness", "bin", "rex-harness.mjs")
	return rex.Config{Executable: absolute, Args: []string{bin}, Root: r.root, PublicErrors: true}, receipt.Config{Runtime: absolute, Entry: bin, Root: r.root}, nil
}
func (r externalRex) Call(ctx context.Context, operation string, params Object) (Value, error) {
	config, _, err := r.config()
	if err != nil {
		return nil, err
	}
	client, err := rex.NewClient(config)
	if err != nil {
		return nil, err
	}
	return client.Call(ctx, operation, params)
}
func (r externalRex) WorkItemStatus(ctx context.Context, selector WorkItemSelector) (RexLookup, error) {
	_, config, err := r.config()
	if err != nil {
		return RexLookup{}, err
	}
	raw, found, err := receipt.Status(ctx, config, selector.WorkItemKey)
	return RexLookup{found, raw}, err
}
func Default(root, installation string) (*Host, error) {
	state, err := storage.New(root)
	if err != nil {
		return nil, err
	}
	installation = rex.ResolveRoot(installation, state.Root)
	return New(HostConfig{Workspace: WorkspaceIdentity{Root: state.Root}, State: statePort{state}, Rex: externalRex{state.Root, installation, os.Getenv("AIOS_REX_RUNTIME")}, Providers: providerResolver{installation: installation}})
}
func decode(raw []byte) j.Value {
	if len(raw) == 0 {
		return p.Of(nil)
	}
	v, err := j.Parse(raw)
	if err != nil {
		return p.Of(nil)
	}
	return v
}
func request(turn DeclaredTurn) j.Value {
	return policy.Request(turn)
}
