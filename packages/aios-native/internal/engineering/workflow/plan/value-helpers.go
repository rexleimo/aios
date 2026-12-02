package plan

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Coalesce returns the first non-nullish value, or the last value when all are
// nullish (or Missing when no values are passed).
func Coalesce(values ...Value) Value {
	for _, v := range values {
		if !v.Nullish() {
			return v
		}
	}
	if len(values) > 0 {
		return values[len(values)-1]
	}
	return Value{}
}

// FormatNumber formats a float64 using Go standard formatting (integers below
// 1e15 without exponent, otherwise %g).
func FormatNumber(n float64) string {
	return formatNumber(n)
}

// Clone returns a deep copy of a Value.
func Clone(v Value) Value {
	switch v.Kind {
	case ArrayKind:
		out := Value{Kind: ArrayKind, Items: make([]Value, len(v.Items))}
		for i, item := range v.Items {
			out.Items[i] = Clone(item)
		}
		return out
	case ObjectKind:
		out := Value{Kind: ObjectKind, Members: make([]Member, len(v.Members))}
		for i, m := range v.Members {
			out.Members[i] = Member{Key: m.Key, Value: Clone(m.Value)}
		}
		return out
	default:
		return v
	}
}

// MarshalJSONValue marshals any Go value to compact JSON without HTML escaping.
func MarshalJSONValue(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// MarshalIndentJSONValue marshals any Go value to indented JSON without HTML escaping.
func MarshalIndentJSONValue(v any, prefix, indent string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent(prefix, indent)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// RequireObject verifies v is an ObjectKind value.
func RequireObject(v Value) error {
	if v.Kind != ObjectKind {
		return fmt.Errorf("expected JSON object")
	}
	return nil
}
