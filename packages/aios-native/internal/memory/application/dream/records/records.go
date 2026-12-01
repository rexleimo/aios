// Package records owns Dream proposal and governance record storage. Planning
// stays in Learning; this owner preserves the broker's current deny contract.
package records

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	queryvalue "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

//go:embed contract.json
var contractJSON []byte

type Service struct{ Canonical *store.Store }

func (s Service) root(parts ...string) string {
	return filepath.Join(append([]string{s.Canonical.MemoRoot, "dream"}, parts...)...)
}
func parse(raw string) (j.Value, error) {
	if _, err := text16.DecodeOrdered([]byte(raw)); err != nil {
		return j.Value{}, &text16.ValueError{Name: "SyntaxError", Message: queryvalue.JSONError([]byte(raw), err)}
	}
	return j.Parse([]byte(raw))
}
func sourceString(value j.Value) (string, error) {
	if err := value.CheckCoercion(); err != nil {
		return "", &text16.ValueError{Name: "TypeError", Message: err.Error()}
	}
	return value.JSString(), nil
}
func prop(value j.Value, key string) (j.Value, error) {
	if value.Nullish() {
		return j.Value{}, &text16.ValueError{Name: "TypeError", Message: "Cannot read properties of " + value.JSString() + " (reading '" + key + "')"}
	}
	return value.Get(key), nil
}
func same(a, b j.Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case j.Undefined, j.Null:
		return true
	case j.String:
		return a.Text == b.Text
	case j.Boolean:
		return a.Bool == b.Bool
	case j.Number:
		return a.Num == b.Num
	}
	return false
}
func (s Service) sort(rows []j.Value, key string, descending bool) error {
	if len(rows) < 2 {
		return nil
	}
	u, err := icu.NewWithDirectory(s.Canonical.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return err
	}
	defer u.Close()
	var failed error
	sort.SliceStable(rows, func(a, b int) bool {
		if failed != nil {
			return false
		}
		if descending {
			a, b = b, a
		}
		left, err := prop(rows[a], key)
		if err != nil {
			failed = err
			return false
		}
		ls, err := sourceString(j.First(left, j.Str("")))
		if err != nil {
			failed = err
			return false
		}
		right, err := prop(rows[b], key)
		if err != nil {
			failed = err
			return false
		}
		rs, err := sourceString(j.First(right, j.Str("")))
		if err != nil {
			failed = err
			return false
		}
		return u.Compare(ls, rs) < 0
	})
	if failed != nil {
		return failed
	}
	return u.Err()
}

func (s Service) WriteProposal(ctx context.Context, proposal j.Value) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	id, err := prop(proposal, "proposalId")
	if err != nil {
		return "", err
	}
	if id.Kind != j.String {
		return "", &text16.ValueError{Name: "TypeError", Message: "proposal.proposalId.replace is not a function"}
	}
	file := s.root("proposals", strings.ReplaceAll(id.Text, ":", "-")+".json")
	raw, err := j.Stringify(proposal, 2)
	if err != nil {
		return "", err
	}
	if err = files.AtomicText(file, string(raw)+"\n"); err != nil {
		return "", err
	}
	return file, nil
}

func (s Service) Proposals(ctx context.Context) ([]j.Value, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.root("proposals"))
	if errors.Is(err, os.ErrNotExist) {
		return []j.Value{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := []j.Value{}
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, j.Obj(j.Field("path", j.Str(s.root("proposals", entry.Name())))))
		}
	}
	if err = s.sort(names, "path", false); err != nil {
		return nil, err
	}
	rows := []j.Value{}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		file := name.Get("path").Text
		raw, err := files.ReadRequired(file)
		if err != nil {
			return nil, err
		}
		v, err := parse(raw)
		if err != nil {
			return nil, err
		}
		if v.Get("kind").Kind != j.String || v.Get("kind").Text != "memo.dream-consolidation-proposal" || !v.Get("proposalId").Truthy() {
			continue
		}
		v.Set("proposalPath", j.Str(file))
		rows = append(rows, v)
	}
	return rows, nil
}

func (s Service) Receipts(ctx context.Context, proposalID j.Value) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	raw, err := files.ReadText(s.root("governance", "events.jsonl"))
	if err != nil {
		return j.Value{}, err
	}
	rows := []j.Value{}
	for _, line := range strings.Split(raw, "\n") {
		if text16.TrimSpace(line) == "" {
			continue
		}
		v, err := parse(line)
		if err != nil {
			return j.Value{}, err
		}
		if v.Get("kind").Kind != j.String || v.Get("kind").Text != "memo.dream-governance-receipt" {
			continue
		}
		if !proposalID.Truthy() || same(v.Get("proposalId"), proposalID) {
			rows = append(rows, v)
		}
	}
	if err = s.sort(rows, "at", false); err != nil {
		return j.Value{}, err
	}
	return j.Arr(rows...), nil
}

func initial() j.Value {
	return j.Obj(j.Field("status", j.Str("proposed")), j.Field("approval", j.Value{Kind: j.Null}), j.Field("archive", j.Value{Kind: j.Null}), j.Field("gc", j.Value{Kind: j.Null}), j.Field("latest", j.Value{Kind: j.Null}))
}

// Fold returns ordered Map entries, the native inward representation of the
// source Map. Receipt rows remain values; no authority comes from their identity.
func Fold(receipts j.Value) (j.Value, error) {
	if receipts.Kind != j.Array {
		return j.Value{}, &text16.ValueError{Name: "TypeError", Message: "receipts is not iterable"}
	}
	entries := []j.Value{}
	for _, receipt := range receipts.Items {
		id, err := sourceString(j.First(receipt.Get("proposalId"), j.Str("")))
		if err != nil {
			return j.Value{}, err
		}
		if id == "" || !same(receipt.Get("decision"), j.Str("ALLOW")) {
			continue
		}
		index := -1
		state := initial()
		for i, entry := range entries {
			if entry.Items[0].Text == id {
				index = i
				state = entry.Items[1]
				break
			}
		}
		state.Set("latest", receipt)
		action := receipt.Get("action")
		for _, rule := range []struct{ action, status, field string }{{"approve", "approved", "approval"}, {"reject", "rejected", ""}, {"archive", "archived", "archive"}, {"gc", "gc", "gc"}, {"restore", "restored", ""}} {
			if same(action, j.Str(rule.action)) {
				state.Set("status", j.Str(rule.status))
				if rule.field != "" {
					state.Set(rule.field, receipt)
				}
				break
			}
		}
		entry := j.Arr(j.Str(id), state)
		if index < 0 {
			entries = append(entries, entry)
		} else {
			entries[index] = entry
		}
	}
	return j.Arr(entries...), nil
}

func stateFor(entries j.Value, id j.Value) j.Value {
	for _, entry := range entries.Items {
		if same(entry.Items[0], id) {
			return entry.Items[1]
		}
	}
	return initial()
}

func (s Service) List(ctx context.Context, status j.Value) (j.Value, error) {
	proposals, err := s.Proposals(ctx)
	if err != nil {
		return j.Value{}, err
	}
	receipts, err := s.Receipts(ctx, j.Value{})
	if err != nil {
		return j.Value{}, err
	}
	states, err := Fold(receipts)
	if err != nil {
		return j.Value{}, err
	}
	rows := []j.Value{}
	for _, p := range proposals {
		state := stateFor(states, p.Get("proposalId"))
		if status.Truthy() && !same(state.Get("status"), status) {
			continue
		}
		actions := p.Get("actions")
		count := 0
		if actions.Kind == j.Array {
			count = len(actions.Items)
		}
		row := j.Obj(j.Field("proposalId", p.Get("proposalId")), j.Field("status", state.Get("status")), j.Field("createdAt", p.Get("createdAt")), j.Field("storage", j.First(p.Get("source").Get("storage"), j.Str(""))), j.Field("spaces", j.First(p.Get("source").Get("spaces"), j.Arr())), j.Field("actionCount", j.Num(float64(count))), j.Field("summary", p.Get("summary")))
		if latest := state.Get("latest"); latest.Truthy() {
			row.Set("lastReceipt", latest)
		}
		rows = append(rows, row)
	}
	if err = s.sort(rows, "createdAt", true); err != nil {
		return j.Value{}, err
	}
	return j.Arr(rows...), nil
}
