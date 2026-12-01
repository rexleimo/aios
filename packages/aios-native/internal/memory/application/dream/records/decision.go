package records

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func Inspect() error {
	return &text16.ValueError{Name: "Error", Message: "Dream proposal inspect requires tombstone review authority", Own: text16.Ordered(text16.Field{Key: "code", Value: "AIOS_DREAM_GOVERNANCE_DENIED"})}
}

var integerPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)

func retention(value j.Value) (j.Value, error) {
	str, err := sourceString(j.First(value, j.Num(30)))
	if err != nil {
		return j.Value{}, err
	}
	prefix := integerPrefix.FindString(text16.TrimSpace(str))
	n, err := strconv.ParseFloat(prefix, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		n = 30
	}
	return j.Num(math.Min(365, math.Max(1, n))), nil
}
func instant(value j.Value) (string, error) {
	if !value.Truthy() {
		return store.FormatISO(time.Now()), nil
	}
	if value.Kind == j.Number {
		if math.IsNaN(value.Num) || math.IsInf(value.Num, 0) || math.Abs(value.Num) > 8640000000000000 {
			return "", &text16.ValueError{Name: "RangeError", Message: "Invalid time value"}
		}
		return store.FormatISO(time.UnixMilli(int64(value.Num))), nil
	}
	if value.Kind == j.Boolean {
		if value.Bool {
			return store.FormatISO(time.UnixMilli(1)), nil
		}
		return store.FormatISO(time.Now()), nil
	}
	raw, err := sourceString(value)
	if err != nil {
		return "", err
	}
	at, ok := dates.Parse(raw)
	if !ok {
		return "", &text16.ValueError{Name: "RangeError", Message: "Invalid time value"}
	}
	return store.FormatISO(at), nil
}

// Decide preserves the original broker-reserved seam. It records a DENY receipt
// and never archives, restores, deletes or promotes an active memory record.
func (s Service) Decide(ctx context.Context, action string, input, identity j.Value) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	valid := false
	for _, name := range []string{"approve", "reject", "archive", "restore", "gc"} {
		valid = valid || action == name
	}
	if !valid {
		return j.Value{}, fmt.Errorf("unsupported Dream governance action: %s", action)
	}
	proposals, err := s.Proposals(ctx)
	if err != nil {
		return j.Value{}, err
	}
	id := input.Get("proposalId")
	proposal := j.Value{Kind: j.Null}
	for _, p := range proposals {
		if same(p.Get("proposalId"), id) {
			proposal = p
			break
		}
	}
	receipts, err := s.Receipts(ctx, id)
	if err != nil {
		return j.Value{}, err
	}
	states, err := Fold(receipts)
	if err != nil {
		return j.Value{}, err
	}
	state := stateFor(states, id)
	reason, err := sourceString(j.First(input.Get("reason"), j.Str("")))
	if err != nil {
		return j.Value{}, err
	}
	reason = text16.Slice(text16.TrimSpace(reason), 0, 500)
	code, capability := "missing_reason", ""
	if reason != "" {
		code, capability = "trusted_authority_unavailable", "broker:"+action
	}
	if proposal.Nullish() {
		code = "proposal_not_found"
	}
	storage, err := sourceString(j.First(proposal.Get("source").Get("storage"), j.Str("file")))
	if err != nil {
		return j.Value{}, err
	}
	if action == "gc" && storage != "file" && storage != "split" {
		code, capability = "gc_unsupported_storage", "broker:gc"
	}
	days := j.First(state.Get("approval").Get("retentionDays"), j.Num(30))
	if action == "approve" {
		days, err = retention(input.Get("retentionDays"))
		if err != nil {
			return j.Value{}, err
		}
	}
	at, err := instant(input.Get("now"))
	if err != nil {
		return j.Value{}, err
	}
	uid, err := uuid.NewRandom()
	if err != nil {
		return j.Value{}, err
	}
	receiptID := uid.String()
	principal := j.Obj()
	for _, key := range []string{"producerType", "principalId", "agentId", "sessionId", "runId", "activationId"} {
		principal.Set(key, j.First(identity.Get(key), j.Str("")))
	}
	manifest := j.First(proposal.Get("sourceManifest"), j.Arr())
	manifestRaw, err := j.Stringify(manifest, 0)
	if err != nil {
		return j.Value{}, err
	}
	ref, manifestHash := "", ""
	if !proposal.Nullish() {
		manifestHash = files.SHA256(string(manifestRaw))
		if p := proposal.Get("proposalPath"); p.Truthy() {
			value, err := sourceString(p)
			if err != nil {
				return j.Value{}, err
			}
			ref = "file:" + value
		}
	}
	contract, err := j.Parse(contractJSON)
	if err != nil {
		return j.Value{}, err
	}
	idText, err := sourceString(j.First(id, j.Str("")))
	if err != nil {
		return j.Value{}, err
	}
	receipt := j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("kind", j.Str("memo.dream-governance-receipt")), j.Field("receiptId", j.Str(receiptID)), j.Field("receiptRef", j.Str("memo:dream/governance/events.jsonl#"+receiptID)), j.Field("proposalId", j.Str(idText)), j.Field("action", j.Str(action)), j.Field("decision", j.Str("DENY")), j.Field("reason", j.Str(reason)), j.Field("reasonCode", j.Str(code)), j.Field("at", j.Str(at)), j.Field("principal", principal), j.Field("authorization", j.Obj(j.Field("capability", j.Str(capability)), j.Field("policyRevision", j.First(identity.Get("policyRevision"), j.Str(""))))), j.Field("planningContract", contract), j.Field("source", j.Obj(j.Field("proposalRef", j.Str(ref)), j.Field("manifestHash", j.Str(manifestHash)), j.Field("eventHashes", manifest))), j.Field("retentionDays", days))
	raw, err := j.Stringify(receipt, 0)
	if err != nil {
		return j.Value{}, err
	}
	if err = files.AppendText(s.root("governance", "events.jsonl"), string(raw)+"\n"); err != nil {
		return j.Value{}, err
	}
	return j.Obj(j.Field("ok", j.Bool(false)), j.Field("receipt", receipt)), nil
}
