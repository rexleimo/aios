package records

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

type GovernanceError struct {
	Code    string
	Message string
}

func (e *GovernanceError) Error() string { return e.Message }

func Inspect() error {
	return &GovernanceError{
		Code:    "AIOS_DREAM_GOVERNANCE_DENIED",
		Message: "Dream proposal inspect requires tombstone review authority",
	}
}

var integerPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)

func retention(value any) float64 {
	raw := "30"
	if value != nil {
		raw = asString(value)
	}
	prefix := integerPrefix.FindString(strings.TrimSpace(raw))
	n, err := strconv.ParseFloat(prefix, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		n = 30
	}
	return math.Min(365, math.Max(1, n))
}

func instant(value any) (string, error) {
	if !truthy(value) {
		return store.FormatISO(time.Now()), nil
	}
	switch v := value.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 8640000000000000 {
			return "", fmt.Errorf("invalid time value")
		}
		return store.FormatISO(time.UnixMilli(int64(v))), nil
	case int:
		return store.FormatISO(time.UnixMilli(int64(v))), nil
	case int64:
		return store.FormatISO(time.UnixMilli(v)), nil
	case bool:
		if v {
			return store.FormatISO(time.UnixMilli(1)), nil
		}
		return store.FormatISO(time.Now()), nil
	default:
		at, ok := dates.Parse(asString(value))
		if !ok {
			return "", fmt.Errorf("invalid time value")
		}
		return store.FormatISO(at), nil
	}
}

func clipRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

// Decide preserves the broker-reserved seam. It records a DENY receipt
// and never archives, restores, deletes or promotes an active memory record.
func (s Service) Decide(ctx context.Context, action string, input, identity map[string]any) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	valid := false
	for _, name := range []string{"approve", "reject", "archive", "restore", "gc"} {
		valid = valid || action == name
	}
	if !valid {
		return nil, fmt.Errorf("unsupported Dream governance action: %s", action)
	}
	proposals, err := s.Proposals(ctx)
	if err != nil {
		return nil, err
	}
	id := asString(getProp(input, "proposalId"))
	var proposal map[string]any
	for _, p := range proposals {
		if asString(p["proposalId"]) == id {
			proposal = p
			break
		}
	}
	receipts, err := s.Receipts(ctx, id)
	if err != nil {
		return nil, err
	}
	state := stateFor(Fold(receipts), id)
	reason := clipRunes(strings.TrimSpace(asString(getProp(input, "reason"))), 500)
	code, capability := "missing_reason", ""
	if reason != "" {
		code, capability = "trusted_authority_unavailable", "broker:"+action
	}
	if proposal == nil {
		code = "proposal_not_found"
	}
	storage := asString(getProp(getProp(proposal, "source"), "storage"))
	if storage == "" {
		storage = "file"
	}
	if action == "gc" && storage != "file" && storage != "split" {
		code, capability = "gc_unsupported_storage", "broker:gc"
	}
	days := getProp(getProp(state, "approval"), "retentionDays")
	if days == nil {
		days = float64(30)
	}
	if action == "approve" {
		days = retention(getProp(input, "retentionDays"))
	}
	at, err := instant(getProp(input, "now"))
	if err != nil {
		return nil, err
	}
	uid, err := uuid.NewRandom()
	if err != nil {
		return nil, err
	}
	receiptID := uid.String()
	principal := map[string]any{}
	for _, key := range []string{"producerType", "principalId", "agentId", "sessionId", "runId", "activationId"} {
		principal[key] = asString(getProp(identity, key))
	}
	manifest := getProp(proposal, "sourceManifest")
	if manifest == nil {
		manifest = []any{}
	}
	manifestRaw, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	ref, manifestHash := "", ""
	if proposal != nil {
		manifestHash = files.SHA256(string(manifestRaw))
		if p := asString(proposal["proposalPath"]); p != "" {
			ref = "file:" + p
		}
	}
	var contract any
	if err := json.Unmarshal(contractJSON, &contract); err != nil {
		return nil, err
	}
	receipt := map[string]any{
		"schemaVersion": float64(1),
		"kind":          "memo.dream-governance-receipt",
		"receiptId":     receiptID,
		"receiptRef":    "memo:dream/governance/events.jsonl#" + receiptID,
		"proposalId":    id,
		"action":        action,
		"decision":      "DENY",
		"reason":        reason,
		"reasonCode":    code,
		"at":            at,
		"principal":     principal,
		"authorization": map[string]any{
			"capability":     capability,
			"policyRevision": asString(getProp(identity, "policyRevision")),
		},
		"planningContract": contract,
		"source": map[string]any{
			"proposalRef":  ref,
			"manifestHash": manifestHash,
			"eventHashes":  manifest,
		},
		"retentionDays": days,
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		return nil, err
	}
	if err = files.AppendText(s.root("governance", "events.jsonl"), string(raw)+"\n"); err != nil {
		return nil, err
	}
	return map[string]any{"ok": false, "receipt": receipt}, nil
}
