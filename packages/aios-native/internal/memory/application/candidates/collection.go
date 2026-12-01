package candidates

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func (s *Service) collect(ctx context.Context, storage, space string) ([]candidate, error) {
	rows, err := s.Canonical.Collect(ctx, storage, space)
	if err != nil {
		return nil, err
	}
	candidates := []candidate{}
	for _, event := range rows {
		if event["scope"] != "project_shared" || event["claimStatus"] != "candidate" {
			continue
		}
		refs, _ := event["refs"].([]string)
		if refs == nil {
			refs = []string{}
		}
		id := valueText(event["eventId"])
		candidates = append(candidates, candidate{Metadata: Metadata{CandidateID: id, SourceType: "memo-event", CreatedAt: valueText(event["ts"]), Scope: valueText(event["scope"]), Role: valueText(event["role"]), RefCount: len(refs)}, text: valueText(event["text"]), refs: refs, provenance: store.ProvenanceDocument(event["provenance"]), source: text16.Ordered(text16.Field{Key: "kind", Value: "memo-event"}, text16.Field{Key: "eventId", Value: id})})
	}
	sessions, err := s.sessions(ctx)
	if err != nil {
		return nil, err
	}
	candidates = append(candidates, sessions...)
	receipts, err := s.ReadReceipts(ctx, "")
	if err != nil {
		return nil, err
	}
	states := FoldTerminalStates(receipts)
	for i := range candidates {
		candidate := &candidates[i]
		candidate.Status = "pending"
		if terminal, ok := states.Get(candidate.CandidateID); ok {
			candidate.Status = terminal.Status
			candidate.LastReceipt = terminal.LastReceipt
		}
		data, err := text16.Stringify(struct {
			CandidateID string   `json:"candidateId"`
			SourceType  string   `json:"sourceType"`
			CreatedAt   string   `json:"createdAt"`
			Scope       string   `json:"scope"`
			Role        string   `json:"role"`
			Text        string   `json:"text"`
			Refs        []string `json:"refs"`
			Provenance  any      `json:"provenance"`
			Source      any      `json:"source"`
		}{candidate.CandidateID, candidate.SourceType, candidate.CreatedAt, candidate.Scope, candidate.Role, candidate.text, candidate.refs, candidate.provenance, candidate.source})
		if err != nil {
			return nil, err
		}
		candidate.SourceHash = files.SHA256(string(data))
	}
	u, err := icu.NewWithDirectory(s.Canonical.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer u.Close()
	sort.SliceStable(candidates, func(i, j int) bool { return u.Compare(candidates[j].CreatedAt, candidates[i].CreatedAt) < 0 })
	return candidates, u.Err()
}
func (s *Service) sessions(ctx context.Context) ([]candidate, error) {
	root := filepath.Join(s.Auxiliary.ContextRoot(true), "sessions")
	entries, err := files.Entries(root, s.Auxiliary.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	out := []candidate{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		file := filepath.Join(root, entry.Name(), "session-close-memory-candidate.json")
		raw, err := files.ReadRequired(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		decoded, err := text16.DecodeOrdered([]byte(raw))
		if err != nil {
			return nil, &text16.ValueError{Name: "SyntaxError", Message: value.JSONError([]byte(raw), err)}
		}
		fields := store.Fields(decoded)
		if fields["claimStatus"] != "candidate" || !text16.JSTruthy(fields["candidateId"]) {
			continue
		}
		refs := []string{}
		if array, ok := fields["refs"].([]any); ok {
			for _, ref := range array {
				refs = append(refs, text16.JSString(ref))
			}
		}
		source := fields["source"]
		if !text16.JSTruthy(source) {
			sessionID := any(text16.Undefined{})
			if value, exists := fields["sessionId"]; exists {
				sessionID = value
			}
			source = text16.Ordered(text16.Field{Key: "kind", Value: "contextdb-session"}, text16.Field{Key: "sessionId", Value: sessionID})
		}
		role := valueText(fields["role"])
		if role == "" {
			role = "assistant"
		}
		out = append(out, candidate{Metadata: Metadata{CandidateID: text16.JSString(fields["candidateId"]), SourceType: "session-close", CreatedAt: valueText(fields["createdAt"]), Scope: "project_shared", Role: role, RefCount: len(refs)}, text: valueText(fields["text"]), refs: refs, source: source})
	}
	return out, nil
}
