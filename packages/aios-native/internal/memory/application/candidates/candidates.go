// Package candidates projects raw candidates and audit receipts. Review authority
// remains unavailable; audit identity never becomes permission to publish.
package candidates

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	default:
		return true
	}
}

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		if x == 0 {
			return "0"
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}

const GovernanceFile = "memory-candidates.jsonl"

func (s *Service) TerminalStatuses(ctx context.Context) (map[string]string, error) {
	receipts, err := s.ReadReceipts(ctx, "")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, entry := range FoldTerminalStates(receipts) {
		if id, ok := entry.CandidateID.(string); ok {
			out[id] = entry.Value.Status
		}
	}
	return out, nil
}

type Service struct{ Canonical, Auxiliary *store.Store }

func New(canonical, auxiliary *store.Store) *Service {
	if auxiliary == nil {
		auxiliary = canonical
	}
	return &Service{canonical, auxiliary}
}

type Query struct {
	Storage, Space, Status string
	IncludeText            bool
}
type DecisionInput struct {
	Storage, Space, CandidateID, Reason string
	RuntimeIdentity                     any
}
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Message }

type Metadata struct {
	CandidateID string `json:"candidateId"`
	SourceType  string `json:"sourceType"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
	Scope       string `json:"scope"`
	Role        string `json:"role"`
	RefCount    int    `json:"refCount"`
	SourceHash  string `json:"sourceHash"`
	LastReceipt any    `json:"lastReceipt,omitempty"`
}
type candidate struct {
	Metadata
	text               string
	refs               []string
	provenance, source any
}
type Terminal struct {
	Status      string
	LastReceipt any
}
type TerminalEntry struct {
	CandidateID any
	Value       Terminal
}
type TerminalStates []TerminalEntry

func (states TerminalStates) Get(id any) (Terminal, bool) {
	for _, entry := range states {
		if comparableID(entry.CandidateID, id) {
			return entry.Value, true
		}
	}
	return Terminal{}, false
}
func comparableID(left, right any) bool {
	a, aOK := left.(string)
	b, bOK := right.(string)
	return aOK && bOK && a == b
}
func FoldTerminalStates(receipts []any) TerminalStates {
	states := TerminalStates{}
	for _, raw := range receipts {
		row := store.Fields(raw)
		if row["decision"] != "ALLOW" || !truthy(row["candidateId"]) {
			continue
		}
		status := ""
		switch row["action"] {
		case "promote":
			status = "promoted"
		case "reject":
			status = "rejected"
		case "expire":
			status = "expired"
		}
		if status == "" {
			continue
		}
		next := Terminal{status, raw}
		found := false
		for i := range states {
			if comparableID(states[i].CandidateID, row["candidateId"]) {
				states[i].Value = next
				found = true
				break
			}
		}
		if !found {
			states = append(states, TerminalEntry{row["candidateId"], next})
		}
	}
	return states
}
func (s *Service) governancePath() string {
	return filepath.Join(s.Auxiliary.ContextRoot(true), "governance", GovernanceFile)
}
func (s *Service) ReadReceipts(ctx context.Context, candidateID string) ([]any, error) {
	if s == nil || s.Auxiliary == nil {
		return nil, fmt.Errorf("readCandidateGovernanceReceipts requires workspaceRoot")
	}
	view, err := files.DefaultReader.ReadJSONL(ctx, s.governancePath(), false)
	if err != nil {
		return nil, err
	}
	rows := []any{}
	for _, raw := range view.Events {
		row := store.Fields(raw)
		if row["kind"] != "memory.candidate-governance-receipt" {
			continue
		}
		if candidateID != "" && row["candidateId"] != candidateID {
			continue
		}
		rows = append(rows, raw)
	}
	u, err := icu.NewWithDirectory(s.Canonical.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer u.Close()
	sort.SliceStable(rows, func(i, j int) bool {
		return u.Compare(valueText(store.Fields(rows[i])["at"]), valueText(store.Fields(rows[j])["at"])) < 0
	})
	return rows, u.Err()
}
func valueText(value any) string {
	if !truthy(value) {
		return ""
	}
	return asString(value)
}
func (s *Service) ListMetadata(ctx context.Context, query Query) ([]Metadata, error) {
	if s == nil || s.Canonical == nil {
		return nil, fmt.Errorf("listMemoryCandidates requires workspaceRoot")
	}
	if query.IncludeText {
		return nil, &Error{"AIOS_MEMO_CANDIDATE_DENIED", "candidate text requires memo review authority"}
	}
	candidates, err := s.collect(ctx, query.Storage, query.Space)
	if err != nil {
		return nil, err
	}
	out := []Metadata{}
	for _, candidate := range candidates {
		if query.Status == "" || query.Status == candidate.Status {
			out = append(out, candidate.Metadata)
		}
	}
	return out, nil
}
func (s *Service) Inspect(context.Context, DecisionInput) (any, error) {
	return nil, &Error{"AIOS_MEMO_CANDIDATE_DENIED", "candidate inspect requires memo review authority"}
}
