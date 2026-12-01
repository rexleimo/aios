package jsonvalue

import "fmt"

// ReplaceContents updates an opt-in reference without changing its identity.
// It is used by transport projections; ordinary values retain value semantics.
func (v *Value) ReplaceContents(next Value) error {
	current := v.data()
	next = next.data()
	if current.Kind != next.Kind || (current.Kind != Object && current.Kind != Array) {
		return fmt.Errorf("ordered reference replacement must retain container kind")
	}
	next.raw = nil
	if v.reference == nil {
		*v = next
		return nil
	}
	cell := v.reference
	cell.value = next
	*v = next
	v.reference = cell
	return nil
}

func (v *Value) Delete(key string) bool {
	current := v.data()
	if current.Kind != Object {
		return false
	}
	for index, member := range current.Members {
		if member.Key == key {
			members := make([]Member, 0, len(current.Members)-1)
			members = append(members, current.Members[:index]...)
			members = append(members, current.Members[index+1:]...)
			current.Members = members
			_ = v.ReplaceContents(current)
			return true
		}
	}
	return true
}
