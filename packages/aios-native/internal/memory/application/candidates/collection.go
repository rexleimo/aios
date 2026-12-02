package candidates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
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
		candidates = append(candidates, candidate{Metadata: Metadata{CandidateID: id, SourceType: "memo-event", CreatedAt: valueText(event["ts"]), Scope: valueText(event["scope"]), Role: valueText(event["role"]), RefCount: len(refs)}, text: valueText(event["text"]), refs: refs, provenance: store.ProvenanceDocument(event["provenance"]), source: struct {
			Kind    string `json:"kind"`
			EventID string `json:"eventId"`
		}{"memo-event", id}})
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
		data, err := json.Marshal(struct {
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
		var decoded any
		if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
			return nil, fmt.Errorf("%s", value.JSONError([]byte(raw), err))
		}
		fields := store.Fields(decoded)
		if fields["claimStatus"] != "candidate" || !truthy(fields["candidateId"]) {
			continue
		}
		refs := []string{}
		if array, ok := fields["refs"].([]any); ok {
			for _, ref := range array {
				refs = append(refs, asString(ref))
			}
		}
		source := fields["source"]
		if !truthy(source) {
			source = struct {
				Kind      string `json:"kind"`
				SessionID any    `json:"sessionId,omitempty"`
			}{"contextdb-session", fields["sessionId"]}
		}
		role := valueText(fields["role"])
		if role == "" {
			role = "assistant"
		}
		out = append(out, candidate{Metadata: Metadata{CandidateID: asString(fields["candidateId"]), SourceType: "session-close", CreatedAt: valueText(fields["createdAt"]), Scope: "project_shared", Role: role, RefCount: len(refs)}, text: valueText(fields["text"]), refs: refs, source: source})
	}
	return out, nil
}
