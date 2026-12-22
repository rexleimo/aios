// Package records owns Dream proposal and governance record storage. Planning
// stays in Learning; this owner preserves the broker's current deny contract.
package records

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

//go:embed contract.json
var contractJSON []byte

type Service struct{ Canonical *store.Store }

func (s Service) root(parts ...string) string {
	return filepath.Join(append([]string{s.Canonical.MemoRoot, "dream"}, parts...)...)
}

func parseJSON(raw string) (map[string]any, error) {
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func getProp(v any, key string) any {
	m, ok := v.(map[string]any)
	if !ok || m == nil {
		return nil
	}
	return m[key]
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case int:
		return x != 0
	default:
		return true
	}
}

func (s Service) sortRows(rows []map[string]any, key string, descending bool) error {
	if len(rows) < 2 {
		return nil
	}
	u, err := icu.NewWithDirectory(s.Canonical.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return err
	}
	defer u.Close()
	sort.SliceStable(rows, func(a, b int) bool {
		if descending {
			a, b = b, a
		}
		return u.Compare(asString(rows[a][key]), asString(rows[b][key])) < 0
	})
	return u.Err()
}

func sanitizeProposalValue(value any) (any, error) {
	switch typed := value.(type) {
	case string:
		result, err := safety.SanitizeIngress(typed, safety.Options{AllowEmpty: true, Target: "dream proposal"})
		if err != nil {
			return nil, err
		}
		return result.Text, nil
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			clean, err := sanitizeProposalValue(item)
			if err != nil {
				return nil, err
			}
			out[key] = clean
		}
		return out, nil
	case []any:
		out := make([]any, len(typed))
		for index, item := range typed {
			clean, err := sanitizeProposalValue(item)
			if err != nil {
				return nil, err
			}
			out[index] = clean
		}
		return out, nil
	default:
		return value, nil
	}
}

func sanitizeProposal(proposal map[string]any) (map[string]any, error) {
	clean, err := sanitizeProposalValue(proposal)
	if err != nil {
		return nil, err
	}
	return clean.(map[string]any), nil
}

func (s Service) WriteProposal(ctx context.Context, proposal map[string]any) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if proposal == nil {
		return "", fmt.Errorf("proposal is required")
	}
	id, ok := proposal["proposalId"].(string)
	if !ok || id == "" {
		return "", fmt.Errorf("proposal.proposalId must be a string")
	}
	clean, err := sanitizeProposal(proposal)
	if err != nil {
		return "", err
	}
	file := s.root("proposals", strings.ReplaceAll(id, ":", "-")+".json")
	raw, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return "", err
	}
	if err = files.AtomicText(file, string(raw)+"\n"); err != nil {
		return "", err
	}
	return file, nil
}

func (s Service) Proposals(ctx context.Context) ([]map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.root("proposals"))
	if errors.Is(err, os.ErrNotExist) {
		return []map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := []map[string]any{}
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, map[string]any{"path": s.root("proposals", entry.Name())})
		}
	}
	if err = s.sortRows(names, "path", false); err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		file := asString(name["path"])
		raw, err := files.ReadRequired(file)
		if err != nil {
			return nil, err
		}
		v, err := parseJSON(raw)
		if err != nil {
			return nil, err
		}
		if asString(v["kind"]) != "memo.dream-consolidation-proposal" || !truthy(v["proposalId"]) {
			continue
		}
		v["proposalPath"] = file
		rows = append(rows, v)
	}
	return rows, nil
}

func (s Service) Receipts(ctx context.Context, proposalID string) ([]map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := files.ReadText(s.root("governance", "events.jsonl"))
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		v, err := parseJSON(line)
		if err != nil {
			return nil, err
		}
		if asString(v["kind"]) != "memo.dream-governance-receipt" {
			continue
		}
		if proposalID == "" || asString(v["proposalId"]) == proposalID {
			rows = append(rows, v)
		}
	}
	if err = s.sortRows(rows, "at", false); err != nil {
		return nil, err
	}
	return rows, nil
}

func initialState() map[string]any {
	return map[string]any{
		"status":   "proposed",
		"approval": nil,
		"archive":  nil,
		"gc":       nil,
		"latest":   nil,
	}
}

func Fold(receipts []map[string]any) map[string]map[string]any {
	states := map[string]map[string]any{}
	for _, receipt := range receipts {
		id := asString(receipt["proposalId"])
		if id == "" || asString(receipt["decision"]) != "ALLOW" {
			continue
		}
		state, ok := states[id]
		if !ok {
			state = initialState()
			states[id] = state
		}
		state["latest"] = receipt
		action := asString(receipt["action"])
		for _, rule := range []struct{ action, status, field string }{
			{"approve", "approved", "approval"},
			{"reject", "rejected", ""},
			{"archive", "archived", "archive"},
			{"gc", "gc", "gc"},
			{"restore", "restored", ""},
		} {
			if action == rule.action {
				state["status"] = rule.status
				if rule.field != "" {
					state[rule.field] = receipt
				}
				break
			}
		}
	}
	return states
}

func stateFor(states map[string]map[string]any, id string) map[string]any {
	if state, ok := states[id]; ok {
		return state
	}
	return initialState()
}

func (s Service) List(ctx context.Context, status string) ([]map[string]any, error) {
	proposals, err := s.Proposals(ctx)
	if err != nil {
		return nil, err
	}
	receipts, err := s.Receipts(ctx, "")
	if err != nil {
		return nil, err
	}
	states := Fold(receipts)
	rows := []map[string]any{}
	for _, p := range proposals {
		state := stateFor(states, asString(p["proposalId"]))
		if status != "" && asString(state["status"]) != status {
			continue
		}
		count := 0
		if actions, ok := p["actions"].([]any); ok {
			count = len(actions)
		}
		storage := asString(getProp(p["source"], "storage"))
		spaces := getProp(p["source"], "spaces")
		if spaces == nil {
			spaces = []any{}
		}
		row := map[string]any{
			"proposalId":  p["proposalId"],
			"status":      state["status"],
			"createdAt":   p["createdAt"],
			"storage":     storage,
			"spaces":      spaces,
			"actionCount": float64(count),
			"summary":     p["summary"],
		}
		if latest := state["latest"]; latest != nil {
			row["lastReceipt"] = latest
		}
		rows = append(rows, row)
	}
	if err = s.sortRows(rows, "createdAt", true); err != nil {
		return nil, err
	}
	return rows, nil
}
