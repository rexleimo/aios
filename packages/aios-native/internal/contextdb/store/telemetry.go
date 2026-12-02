package store

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
)

// AppendMemoryReceiptValue is the one physical receipt writer shared by the
// Memo application and ContextDB's typed host API. It creates no other Store.
const MemoryReceiptFile = "memory-events.jsonl"

func AppendMemoryReceiptValue(ctx context.Context, root, at string, receipt any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	row := map[string]any{
		"schemaVersion": 1,
		"kind":          "aios.memory-receipt",
		"at":            at,
	}
	switch m := receipt.(type) {
	case nil:
	case map[string]any:
		for k, v := range m {
			row[k] = v
		}
	default:
		if raw, err := json.Marshal(receipt); err == nil {
			var decoded map[string]any
			if json.Unmarshal(raw, &decoded) == nil {
				for k, v := range decoded {
					row[k] = v
				}
			}
		}
	}
	file := filepath.Join(root, "telemetry", MemoryReceiptFile)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	return appendJSON(file, row)
}

func (s *Store) AppendMemoryReceipt(ctx context.Context, input contextdb.Record) error {
	return AppendMemoryReceiptValue(ctx, s.Root, s.iso(), input)
}

// Only a derived cost total may overflow: explicit inputs remain finite-only.
// Keep its numeric/presentation value while owning its JSON null projection.
type derivedCostTotal float64

func (n derivedCostTotal) Float64() float64 { return float64(n) }
func (n derivedCostTotal) String() string {
	if math.IsInf(float64(n), 1) {
		return "Infinity"
	}
	return formatFiniteNumber(float64(n))
}
func (n derivedCostTotal) MarshalJSON() ([]byte, error) {
	if math.IsInf(float64(n), 0) || math.IsNaN(float64(n)) {
		return []byte("null"), nil
	}
	return json.Marshal(float64(n))
}

func nonNegative(v any, integer bool) (float64, bool) {
	n, ok := number(v)
	if !ok {
		return 0, false
	}
	if integer {
		n = math.Floor(n)
	}
	return n, n >= 0
}
func normalizeCost(v any) contextdb.Record {
	raw := object(v)
	out := contextdb.Record{}
	for _, key := range []string{"inputTokens", "outputTokens", "totalTokens"} {
		if n, ok := nonNegative(raw[key], true); ok {
			out[key] = n
		}
	}
	if _, ok := out["totalTokens"]; !ok {
		a, aOK := out["inputTokens"]
		b, bOK := out["outputTokens"]
		if aOK || bOK {
			sum := float64(0)
			if aOK {
				sum += a.(float64)
			}
			if bOK {
				sum += b.(float64)
			}
			out["totalTokens"] = sum
			if math.IsInf(sum, 1) {
				out["totalTokens"] = derivedCostTotal(sum)
			}
		}
	}
	if n, ok := nonNegative(raw["usd"], false); ok {
		out["usd"] = n
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
func normalizeTelemetry(v any) contextdb.Record {
	raw := object(v)
	out := contextdb.Record{}
	verification := object(raw["verification"])
	result := text(verification["result"])
	for _, allowed := range []string{"unknown", "passed", "failed", "partial"} {
		if result == allowed {
			check := contextdb.Record{"result": result}
			if evidence := text(verification["evidence"]); evidence != "" {
				check["evidence"] = evidence
			}
			out["verification"] = check
		}
	}
	for _, key := range []string{"retryCount", "elapsedMs"} {
		if n, ok := nonNegative(raw[key], true); ok {
			out[key] = n
		}
	}
	if category := lower(text(raw["failureCategory"])); category != "" {
		out["failureCategory"] = category
	}
	if cost := normalizeCost(raw["cost"]); cost != nil {
		out["cost"] = cost
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
func telemetryLines(v any) []string {
	t := normalizeTelemetry(v)
	if t == nil {
		return []string{"- (none)"}
	}
	lines := []string{}
	if check := object(t["verification"]); len(check) > 0 {
		value := "- Verification: " + stringValue(check["result"])
		if evidence := text(check["evidence"]); evidence != "" {
			value += " (" + evidence + ")"
		}
		lines = append(lines, value)
	}
	for _, item := range []struct{ key, label, suffix string }{{"retryCount", "Retry Count", ""}, {"failureCategory", "Failure Category", ""}, {"elapsedMs", "Elapsed", " ms"}} {
		if value, ok := t[item.key]; ok {
			lines = append(lines, "- "+item.label+": "+stringValue(value)+item.suffix)
		}
	}
	if cost := object(t["cost"]); len(cost) > 0 {
		parts := []string{}
		for _, key := range []string{"inputTokens", "outputTokens", "totalTokens", "usd"} {
			if value, ok := cost[key]; ok {
				parts = append(parts, key+"="+stringValue(value))
			}
		}
		lines = append(lines, "- Cost: "+strings.Join(parts, " "))
	}
	return lines
}
