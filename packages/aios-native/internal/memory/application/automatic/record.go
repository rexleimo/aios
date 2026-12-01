package automatic

import (
	"context"
	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const PolicyRevision = "auto-memory-v1"
const ReceiptFile = contextstore.MemoryReceiptFile

type Service struct{ Canonical, Auxiliary *store.Store }

func New(canonical, auxiliary *store.Store) *Service {
	if auxiliary == nil {
		auxiliary = canonical
	}
	return &Service{canonical, auxiliary}
}

type Input struct {
	TextInput
	SessionID, Agent, TurnID, RunID, Verified, Scope, Supersedes, SourceRef any
}
type Result struct {
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
	Detail      string `json:"detail,omitempty"`
	Target      string `json:"target,omitempty"`
	EventID     string `json:"eventId,omitempty"`
	ClaimStatus string `json:"claimStatus,omitempty"`
	Scope       string `json:"scope,omitempty"`
	Verified    *bool  `json:"verified,omitempty"`
	SourceRef   string `json:"sourceRef,omitempty"`
}

func (s *Service) receipt(result Result) {
	if s == nil || s.Auxiliary == nil {
		return
	}
	row := text16.Ordered(text16.Field{Key: "operation", Value: "write"}, text16.Field{Key: "status", Value: result.Status})
	if result.Reason != "" {
		row.Set("reason", result.Reason)
	}
	if result.Detail != "" {
		row.Set("detail", result.Detail)
	}
	if result.Target != "" {
		row.Set("target", result.Target)
	}
	if result.EventID != "" {
		row.Set("eventId", result.EventID)
	}
	if result.ClaimStatus != "" {
		row.Set("claimStatus", result.ClaimStatus)
	}
	if result.Scope != "" {
		row.Set("scope", result.Scope)
	}
	if result.Verified != nil {
		row.Set("verified", *result.Verified)
	}
	if result.SourceRef != "" {
		row.Set("sourceRef", result.SourceRef)
	}
	_ = contextstore.AppendMemoryReceiptValue(context.Background(), s.Auxiliary.ContextRoot(true), store.FormatISO(time.Now()), row)
}
func autoIdentity(agent, session, run, source, content string, shared bool) *text16.Object {
	capabilities := []string{}
	if shared {
		capabilities = append(capabilities, "memo:publish-shared")
	}
	if agent == "" {
		agent = "aios-agent"
	}
	if source == "" {
		source = "auto-memory:" + session + ":" + text16.JSString(time.Now().UnixMilli())
	}
	if run == "" {
		run = source
	}
	return text16.Ordered(text16.Field{Key: "producerType", Value: "runtime"}, text16.Field{Key: "principalId", Value: "aios:auto-memory"}, text16.Field{Key: "agentId", Value: agent}, text16.Field{Key: "role", Value: "assistant"}, text16.Field{Key: "sessionId", Value: session}, text16.Field{Key: "runId", Value: run}, text16.Field{Key: "policyRevision", Value: PolicyRevision}, text16.Field{Key: "sourceRef", Value: source}, text16.Field{Key: "sourceHash", Value: files.SHA256(content)}, text16.Field{Key: "capabilities", Value: capabilities})
}
func (s *Service) Record(ctx context.Context, input Input) (Result, error) {
	if s == nil || s.Canonical == nil {
		return Result{Status: "skipped", Reason: "missing-root"}, nil
	}
	agent := text16.RootLower(text(input.Agent))
	if agent == "" {
		agent = "aios-agent"
	}
	stable := text(input.SourceRef)
	if stable == "" {
		session := text(input.SessionID)
		if session == "" {
			session = "anonymous"
		}
		turn := text(input.TurnID)
		if turn == "" {
			turn = files.SHA256(text16.JSString(input.Prompt) + "\n" + text16.JSString(input.Response))[:16]
		}
		stable = "auto-memory:" + session + ":" + turn
	}
	memory := BuildText(input.TextInput)
	if store.LengthUTF16(text(memory)) < 12 {
		result := Result{Status: "skipped", Reason: "too-short", SourceRef: stable}
		s.receipt(result)
		return result, nil
	}
	if err := safety.AssertSafe(memory, safety.Options{Target: "automatic memory"}); err != nil {
		result := Result{Status: "skipped", Reason: "unsafe-content", Detail: clip(err.Error(), 160), SourceRef: stable}
		s.receipt(result)
		return result, nil
	}
	storage, err := s.Auxiliary.ActiveStorage()
	if err != nil {
		return Result{}, err
	}
	existing, err := recall.ListMemoEvents(ctx, s.Canonical, storage, recall.Options{Space: "default", Agent: agent, Limit: 5000, IncludeCandidates: true, IncludeInvalid: true})
	if err != nil {
		return Result{}, err
	}
	for _, event := range existing {
		for _, ref := range store.Refs(event["refs"]) {
			if ref == stable {
				result := Result{Status: "duplicate", Target: "memo", EventID: text(event["eventId"]), SourceRef: stable}
				s.receipt(result)
				return result, nil
			}
		}
	}
	failed := false
	switch text16.RootLower(text(input.Outcome)) {
	case "failed", "error", "blocked", "retry-needed":
		failed = true
	}
	verified := text16.JSTruthy(input.Verified)
	scope := input.Scope
	if !text16.JSTruthy(scope) {
		scope = "agent_private"
		if verified && !failed {
			scope = "project_shared"
		}
	}
	references := refs(input.Refs)
	entities := []string{}
	for _, ref := range references {
		if len(ref) >= 5 && ref[:5] == "auto-" {
			continue
		}
		if len(ref) >= 10 && ref[:10] == "contextdb:" {
			continue
		}
		entities = append(entities, ref)
	}
	references = append(references, stable)
	outcome := text(input.Outcome)
	if outcome == "" {
		outcome = "success"
	}
	turn := text16.Ordered(text16.Field{Key: "turnId", Value: text(input.TurnID)}, text16.Field{Key: "turnType", Value: "side"}, text16.Field{Key: "environment", Value: "auto-memory"}, text16.Field{Key: "hindsightStatus", Value: "evaluated"}, text16.Field{Key: "outcome", Value: outcome}, text16.Field{Key: "verified", Value: verified})
	event, err := s.Auxiliary.Append(ctx, map[string]any{"storage": storage, "space": "default", "text": memory, "refs": references, "scope": scope, "agent": agent, "entities": entities, "confidence": "medium", "evidenceRef": stable, "validAt": store.FormatISO(time.Now()), "supersedes": refs(input.Supersedes), "runtimeIdentity": autoIdentity(agent, text(input.SessionID), text(input.RunID), stable, memory, false), "turn": turn})
	if err != nil {
		result := Result{Status: "error", Reason: clip(err.Error(), 180), SourceRef: stable}
		s.receipt(result)
		return result, nil
	}
	result := Result{Status: "saved", Target: "memo", EventID: text(event["eventId"]), ClaimStatus: text(event["claimStatus"]), Scope: text(event["scope"]), Verified: &verified, SourceRef: stable}
	s.receipt(result)
	return result, nil
}
func MarkUseful(ctx context.Context, s *store.Store, input recall.FeedbackInput) recall.FeedbackResult {
	input.Signal = "useful"
	return recall.RecordFeedback(ctx, s, input)
}
