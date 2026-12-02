package candidates

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

type Principal struct {
	ProducerType string `json:"producerType"`
	PrincipalID  string `json:"principalId"`
	AgentID      string `json:"agentId"`
	SessionID    string `json:"sessionId"`
	RunID        string `json:"runId"`
	ActivationID string `json:"activationId"`
}
type Authorization struct {
	Capability     string `json:"capability"`
	PolicyRevision string `json:"policyRevision"`
}
type Source struct {
	Ref  string `json:"ref"`
	Hash string `json:"hash"`
}
type Safety struct {
	OK bool   `json:"ok"`
	ID string `json:"id"`
}
type Receipt struct {
	SchemaVersion int           `json:"schemaVersion"`
	Kind          string        `json:"kind"`
	ReceiptID     string        `json:"receiptId"`
	ReceiptRef    string        `json:"receiptRef"`
	CandidateID   string        `json:"candidateId"`
	SourceType    string        `json:"sourceType"`
	Action        string        `json:"action"`
	Decision      string        `json:"decision"`
	Reason        string        `json:"reason"`
	ReasonCode    string        `json:"reasonCode"`
	At            string        `json:"at"`
	Principal     Principal     `json:"principal"`
	Authorization Authorization `json:"authorization"`
	Source        Source        `json:"source"`
	Safety        *Safety       `json:"safety,omitempty"`
}
type Decision struct {
	OK      bool    `json:"ok"`
	Receipt Receipt `json:"receipt"`
}

func isSpace(r rune) bool { return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff' }
func shortText(text string) string {
	return store.SliceUTF16(strings.TrimFunc(text, isSpace), 0, 500)
}
func (s *Service) Decide(ctx context.Context, action string, input DecisionInput) (Decision, error) {
	if action != "promote" && action != "reject" && action != "expire" {
		return Decision{}, fmt.Errorf("unsupported candidate action: %s", action)
	}
	if s == nil || s.Canonical == nil {
		return Decision{}, fmt.Errorf("%sMemoryCandidate requires workspaceRoot", action)
	}
	identity := store.NormalizeRuntimeIdentity(input.RuntimeIdentity)
	candidates, err := s.collect(ctx, input.Storage, input.Space)
	if err != nil {
		return Decision{}, err
	}
	var selected *candidate
	for i := range candidates {
		if candidates[i].CandidateID == input.CandidateID {
			selected = &candidates[i]
			break
		}
	}
	var scan *safety.Result
	if action == "promote" && selected != nil {
		result := safety.Scan(selected.text, safety.Options{AllowEmpty: true})
		scan = &result
	}
	reasonCode, capability := "missing_reason", ""
	if shortText(input.Reason) != "" {
		reasonCode = "trusted_authority_unavailable"
		capability = "broker:" + action
	}
	if selected == nil {
		reasonCode = "candidate_not_found"
	} else if selected.Status != "pending" {
		reasonCode = "candidate_not_pending"
	}
	if selected != nil && scan != nil && !scan.OK {
		reasonCode = "unsafe_content"
	}
	reason := input.Reason
	if reasonCode == "unsafe_content" {
		reason = scan.Reason
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return Decision{}, err
	}
	receipt := Receipt{SchemaVersion: 1, Kind: "memory.candidate-governance-receipt", ReceiptID: id.String(), ReceiptRef: "contextdb:governance/" + GovernanceFile + "#" + id.String(), CandidateID: input.CandidateID, SourceType: "unknown", Action: action, Decision: "DENY", Reason: shortText(reason), ReasonCode: reasonCode, At: store.FormatISO(time.Now()), Principal: Principal{valueText(identity["producerType"]), valueText(identity["principalId"]), valueText(identity["agentId"]), valueText(identity["sessionId"]), valueText(identity["runId"]), valueText(identity["activationId"])}, Authorization: Authorization{capability, valueText(identity["policyRevision"])}, Source: Source{Ref: "candidate:" + input.CandidateID}}
	if selected != nil {
		receipt.SourceType = selected.SourceType
		receipt.Source = Source{Ref: selected.SourceType + ":" + selected.CandidateID, Hash: selected.SourceHash}
	}
	if scan != nil {
		receipt.Safety = &Safety{scan.OK, scan.ID}
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		return Decision{}, err
	}
	if err = files.AppendText(s.governancePath(), string(data)+"\n"); err != nil {
		return Decision{}, err
	}
	return Decision{OK: false, Receipt: receipt}, nil
}
