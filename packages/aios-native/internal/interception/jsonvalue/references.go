package jsonvalue

import "fmt"

// referenceCell is an opt-in reference view of the existing ordered value.
// Parsing, scalar semantics and storage formats have one owner and are unchanged.
// Ordinary non-reference Value copies retain their existing value semantics.
type referenceCell struct{ value Value }
type ReferenceKey struct{ cell *referenceCell }

func (v Value) data() Value {
	if v.reference != nil {
		return v.reference.value
	}
	return v
}
func (v Value) View() Value {
	if v.reference == nil {
		return v
	}
	current := v.reference.value
	current.reference = v.reference
	return current
}
func Reference(v Value) Value {
	if v.reference != nil || (v.Kind != Object && v.Kind != Array) {
		return v
	}
	cell := &referenceCell{value: v}
	v.reference = cell
	return v
}
func References(v Value) Value {
	if v.reference != nil {
		return v
	}
	switch v.Kind {
	case Object:
		v.Members = append([]Member(nil), v.Members...)
		for i, m := range v.Members {
			v.Members[i].Value = References(m.Value)
		}
	case Array:
		v.Items = append([]Value(nil), v.Items...)
		for i, x := range v.Items {
			v.Items[i] = References(x)
		}
	default:
		return v
	}
	return Reference(v)
}
func Identity(v Value) (ReferenceKey, bool) { return ReferenceKey{v.reference}, v.reference != nil }
func SameReference(a, b Value) bool         { return a.reference != nil && a.reference == b.reference }
func (v *Value) SetIndex(index int, value Value) error {
	if v.Kind != Array || index < 0 {
		return fmt.Errorf("ordered array index is invalid")
	}
	current := v.data()
	if index >= len(current.Items) {
		items := make([]Value, index+1)
		copy(items, current.Items)
		current.Items = items
	}
	current.Items[index] = value
	current.raw = nil
	if v.reference != nil {
		cell := v.reference
		cell.value = current
		*v = current
		v.reference = cell
	} else {
		*v = current
	}
	return nil
}
func (v *Value) Append(values ...Value) error {
	if v.Kind != Array {
		return fmt.Errorf("ordered value is not an array")
	}
	current := v.data()
	current.Items = append(current.Items, values...)
	current.raw = nil
	if v.reference != nil {
		cell := v.reference
		cell.value = current
		*v = current
		v.reference = cell
	} else {
		*v = current
	}
	return nil
}

type CircularError struct{ Constructor string }

func (e *CircularError) Error() string { return "Converting circular structure to JSON" }
