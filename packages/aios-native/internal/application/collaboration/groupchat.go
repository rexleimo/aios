package collaboration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
	wfplan "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/catalogue"
)

const contextRedaction = "[REDACTED_ORCHESTRATOR_CONTEXT]"

func redactionTerms(executionContext map[string]any) []string {
	raw, _ := executionContext["redactionTexts"].([]any)
	out := []string{}
	seen := map[string]bool{}
	for _, item := range raw {
		if item == nil {
			continue
		}
		s := mcpString(item)
		if s != "" && !seen[s] {
			out = append(out, s)
			seen[s] = true
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return len(out[a]) > len(out[b]) })
	return out
}

func redactExecutionText(value string, terms []string) string {
	for _, term := range terms {
		value = strings.ReplaceAll(value, term, contextRedaction)
	}
	return value
}

func redactExecutionValue(v any, terms []string) any {
	switch x := v.(type) {
	case string:
		return redactExecutionText(x, terms)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = redactExecutionValue(item, terms)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			out[k] = redactExecutionValue(item, terms)
		}
		return out
	default:
		return v
	}
}

// GroupchatRuntime consumes an actual managed speaker supplied at composition.
// Conversation scheduling and source report projection stay separate from the
// sole Execution invocation/profile/process owner used by that speaker.
type GroupchatRuntime struct {
	Root    string
	Config  groupchat.Config
	Speaker groupchat.SpeakerPort
}

// defaultGroupchat binds the existing conversation and invocation engines. Model
// selection and argv remain the prepared route/Profile ports, never report text.
type defaultGroupchat struct {
	root, installation string
	Execution          groupchat.InvocationExecutionPort
	Ports              PhaseBindings
}

func (g *defaultGroupchat) ExecuteDispatch(ctx context.Context, plan dag.Plan, dispatch dag.Dispatch, concurrency int) ([]dag.Run, map[string]any, error) {
	client := strings.TrimSpace(plan.RuntimeClient)
	if client == "" {
		client = strings.TrimSpace(g.Ports.Client)
	}
	if client == "" {
		return nil, nil, errors.New("AIOS_SUBAGENT_CLIENT is required for groupchat-runtime live execution.")
	}
	cards, _, err := catalogue.Load(g.installation)
	if err != nil {
		return nil, nil, err
	}
	contextValue := map[string]any{}
	if len(plan.ExecutionContext) > 0 {
		if err = json.Unmarshal(plan.ExecutionContext, &contextValue); err != nil {
			return nil, nil, err
		}
	}
	speaker := &defaultGroupchatSpeaker{execution: g.Execution, profiles: g.Ports.Profiles, routing: g.Ports.Routing, materials: g.Ports.Materials, compression: g.Ports.Compression, client: client, cards: cards, context: contextValue, plan: plan, dispatch: dispatch}
	if speaker.compression == nil {
		speaker.compression = bindings.OuterCompression{CWD: g.root}
	}
	config := groupchat.Config{MaxRounds: 10, Concurrency: concurrency, TimeoutMS: g.Ports.Timeout.Milliseconds()}
	return (GroupchatRuntime{Root: g.root, Config: config, Speaker: speaker}).ExecuteDispatch(ctx, plan, dispatch, concurrency)
}

type defaultGroupchatSpeaker struct {
	execution   groupchat.InvocationExecutionPort
	profiles    phase.ProfilePort
	routing     phase.RoutingPort
	materials   phase.PromptMaterials
	compression turn.CompressionPort
	client      string
	cards       wfplan.Value
	context     map[string]any
	plan        dag.Plan
	dispatch    dag.Dispatch
}

func (s *defaultGroupchatSpeaker) Speak(ctx context.Context, request groupchat.Request) (response groupchat.Response, err error) {
	if s.execution == nil || s.profiles == nil || s.materials == nil {
		return response, errors.New("canonical groupchat invocation/profile/material bindings required")
	}
	job := dag.Job{Role: request.Role}
	for _, candidate := range s.dispatch.Jobs {
		if candidate.Type == "phase" && candidate.Role == request.Role {
			job = candidate
			break
		}
	}
	client := s.client
	if len(job.Launch.ModelRouting) > 0 && string(job.Launch.ModelRouting) != "null" {
		if s.routing == nil {
			return response, errors.New("canonical groupchat model/client routing binding unavailable")
		}
		client, err = s.routing.Client(ctx, client, job)
		if err != nil {
			return response, err
		}
	}
	system := groupchat.SystemInput{AgentRole: request.Role}
	for _, member := range s.cards.Members {
		card := member.Value
		if (job.Launch.Agent != "" && member.Key == job.Launch.Agent) || (job.Launch.Agent == "" && card.Get("role").Text == request.Role) {
			system.AgentPrompt = card.Get("systemPrompt").Text
			system.AgentRole = card.Get("role").Text
			system.Target = card.Get("handoffTarget").Text
			break
		}
	}
	if job.Launch.Agent != "" && system.AgentPrompt == "" {
		return response, fmt.Errorf("unknown canonical groupchat agent: %s", job.Launch.Agent)
	}
	if len(job.Launch.ModelRouting) > 0 && string(job.Launch.ModelRouting) != "null" {
		system.Routing, err = s.materials.RoutingSection(ctx, job.Launch.ModelRouting)
		if err != nil {
			return response, err
		}
	}
	// Groupchat passes its entire prepared prompt as user text; system flags stay
	// empty, exactly as the source one-shot spawn contract requires.
	input, err := s.profiles.Invocation(ctx, client, phase.Prepared{}, job)
	if err != nil {
		return response, err
	}
	if resources, ok := s.profiles.(phase.ProfileResources); ok {
		defer func() { err = errors.Join(err, resources.ReleaseInvocation(input)) }()
	}
	terms := redactionTerms(s.context)
	redactHandoff := func(value dag.Handoff) dag.Handoff {
		raw, marshalErr := json.Marshal(value)
		if marshalErr != nil {
			return value
		}
		var parsed any
		if parseErr := json.Unmarshal(raw, &parsed); parseErr != nil {
			return value
		}
		raw, _ = json.Marshal(redactExecutionValue(parsed, terms))
		var result dag.Handoff
		if json.Unmarshal(raw, &result) != nil {
			return value
		}
		return result
	}
	delivered, _ := s.context["text"].(string)
	actual := groupchat.InvocationSpeaker{Execution: s.execution, Compression: s.compression, Input: input, System: system, Items: s.plan.WorkItems, Delivered: delivered, RedactText: func(text string) string { return redactExecutionText(text, terms) }, RedactHandoff: redactHandoff}
	response, err = actual.Speak(ctx, request)
	if len(job.Launch.ModelRouting) > 0 && string(job.Launch.ModelRouting) != "null" {
		var route any
		if decodeErr := json.Unmarshal(job.Launch.ModelRouting, &route); decodeErr != nil {
			return response, errors.Join(err, decodeErr)
		}
		response.Routing = route
	}
	return response, err
}

var _ groupchat.InvocationExecutionPort = (*execution.Executor)(nil)

var _ application.RuntimePort = GroupchatRuntime{}

func (g GroupchatRuntime) ExecuteDispatch(ctx context.Context, plan dag.Plan, _ dag.Dispatch, concurrency int) ([]dag.Run, map[string]any, error) {
	config := g.Config
	if config.MaxRounds == 0 {
		config.MaxRounds = 10
	}
	config.Concurrency = concurrency
	result, err := groupchat.Run(ctx, plan, config, g.Root, g.Speaker)
	if err != nil {
		return nil, nil, err
	}
	runs := []dag.Run{}
	executors, details, outputs := []string{}, []map[string]any{}, []map[string]any{}
	seen := map[string]bool{}
	for _, entry := range result.History {
		handoff := entry.Handoff
		status := "completed"
		// The source adapter maps only 'blocked' here, even though conversation
		// termination also recognises 'needs-input'. Preserve that distinction.
		if handoff.Status == "blocked" {
			status = "blocked"
		}
		run := dag.Run{ID: fmt.Sprintf("gc-%d", entry.Turn), Type: "phase", Role: entry.Role, Executor: entry.Speaker, Label: entry.Speaker, Depends: []string{}, Status: status, Input: dag.InputSummary{Count: 0, Types: []string{}}, Output: dag.Output{Type: "handoff", Payload: &handoff}}
		if entry.Routing != nil {
			raw, err := json.Marshal(entry.Routing)
			if err != nil {
				return nil, nil, err
			}
			run.ModelRouting = raw
		}
		runs = append(runs, run)
		outputs = append(outputs, map[string]any{"jobId": run.ID, "outputType": "handoff"})
		if !seen[entry.Speaker] {
			seen[entry.Speaker] = true
			executors = append(executors, entry.Speaker)
			details = append(details, map[string]any{"id": entry.Speaker, "label": entry.Speaker})
		}
	}
	runtime, err := application.RuntimeView("groupchat-runtime", "live")
	if err != nil {
		return nil, nil, err
	}
	return runs, map[string]any{"mode": "live", "ok": result.OK, "executorRegistry": executors, "executorDetails": details, "jobRuns": runs, "finalOutputs": outputs, "runtime": runtime}, nil
}
