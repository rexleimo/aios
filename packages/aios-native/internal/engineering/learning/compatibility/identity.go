package compatibility

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"math"
)

func SameValueZero(left, right Value) bool {
	if left.Kind != right.Kind {
		return false
	}
	switch left.Kind {
	case j.Undefined, j.Null:
		return true
	case j.String:
		return left.Text == right.Text
	case j.Number:
		return left.Num == right.Num || math.IsNaN(left.Num) && math.IsNaN(right.Num)
	case j.Boolean:
		return left.Bool == right.Bool
	default:
		return j.SameReference(left, right)
	}
}
func UniqueTruthy(items Value) Value {
	out := A()
	for _, value := range items.Items {
		if !value.Truthy() {
			continue
		}
		seen := false
		for _, prior := range out.Items {
			if SameValueZero(value, prior) {
				seen = true
				break
			}
		}
		if !seen {
			_ = out.Append(value)
		}
	}
	return out
}

// SetValues projects the value collections supported by the closed SDK graph.
func SetValues(value Value) (Value, error) {
	items := value.View().Items
	if value.Kind == j.String {
		items = StringCharacters(value.Text)
	} else if !value.Nullish() && value.Kind != j.Array {
		kind := "object"
		if value.Kind == j.Number {
			kind = "number " + value.JSString()
		} else if value.Kind == j.Boolean {
			kind = "boolean " + value.JSString()
		}
		return Value{}, &Error{Name: "TypeError", Message: kind + " is not iterable (cannot read property Symbol(Symbol.iterator))"}
	}
	out := A()
	for _, item := range items {
		seen := false
		for _, prior := range out.View().Items {
			if SameValueZero(item, prior) {
				seen = true
				break
			}
		}
		if !seen {
			_ = out.Append(item)
		}
	}
	return out, nil
}
