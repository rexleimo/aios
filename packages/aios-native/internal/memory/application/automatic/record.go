package automatic

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

const PolicyRevision = "auto-memory-v1"
const ReceiptFile = "memory-events.jsonl"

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

type memoryReceipt struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	At            string `json:"at"`
	Operation     string `json:"operation"`
	Status        string `json:"status"`
	Reason        string `json:"reason,omitempty"`
	Detail        string `json:"detail,omitempty"`
	Target        string `json:"target,omitempty"`
	EventID       string `json:"eventId,omitempty"`
	ClaimStatus   string `json:"claimStatus,omitempty"`
	Scope         string `json:"scope,omitempty"`
	Verified      *bool  `json:"verified,omitempty"`
	SourceRef     string `json:"sourceRef,omitempty"`
}

func (s *Service) receipt(result Result) {
	if s == nil || s.Auxiliary == nil {
		return
	}
	row := memoryReceipt{
		SchemaVersion: 1,
		Kind:          "aios.memory-receipt",
		At:            store.FormatISO(time.Now()),
		Operation:     "write",
		Status:        result.Status,
		Reason:        result.Reason,
		Detail:        result.Detail,
		Target:        result.Target,
		EventID:       result.EventID,
		ClaimStatus:   result.ClaimStatus,
		Scope:         result.Scope,
		Verified:      result.Verified,
		SourceRef:     result.SourceRef,
	}
	data, err := json.Marshal(row)
	if err != nil {
		return
	}
	_ = files.AppendText(filepath.Join(s.Auxiliary.ContextRoot(true), "telemetry", ReceiptFile), string(data)+"\n")
}
func autoIdentity(agent, session, run, source, content string, shared bool) map[string]any {
	capabilities := []string{}
	if shared {
		capabilities = append(capabilities, "memo:publish-shared")
	}
	if agent == "" {
		agent = "aios-agent"
	}
	if source == "" {
		source = "auto-memory:" + session + ":" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	}
	if run == "" {
		run = source
	}
	return map[string]any{
		"producerType":   "runtime",
		"principalId":    "aios:auto-memory",
		"agentId":        agent,
		"role":           "assistant",
		"sessionId":      session,
		"runId":          run,
		"policyRevision": PolicyRevision,
		"sourceRef":      source,
		"sourceHash":     files.SHA256(content),
		"capabilities":   capabilities,
	}
}
func (s *Service) Record(ctx context.Context, input Input) (Result, error) {
	if s == nil || s.Canonical == nil {
		return Result{Status: "skipped", Reason: "missing-root"}, nil
	}
	agent := rootLower(text(input.Agent))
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
			turn = files.SHA256(jsString(input.Prompt) + "\n" + jsString(input.Response))[:16]
		}
		stable = "auto-memory:" + session + ":" + turn
	}
	memory := BuildText(input.TextInput)
	if store.LengthUTF16(text(memory)) < 12 {
		result := Result{Status: "skipped", Reason: "too-short", SourceRef: stable}
		s.receipt(result)
		return result, nil
	}
	if _, err := safety.SanitizeIngress(memory, safety.Options{Target: "automatic memory"}); err != nil {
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
	switch rootLower(text(input.Outcome)) {
	case "failed", "error", "blocked", "retry-needed":
		failed = true
	}
	verified := jsTruthy(input.Verified)
	scope := input.Scope
	if !jsTruthy(scope) {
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
	turn := map[string]any{
		"turnId":          text(input.TurnID),
		"turnType":        "side",
		"environment":     "auto-memory",
		"hindsightStatus": "evaluated",
		"outcome":         outcome,
		"verified":        verified,
	}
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
