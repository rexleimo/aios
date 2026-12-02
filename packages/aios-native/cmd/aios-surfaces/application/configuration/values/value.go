// Package values owns ordered JSON values at the surfaces compatibility boundary.
package values

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
)

type Kind uint8

const (
	Undefined Kind = iota
	Null
	Boolean
	Number
	String
	Array
	Object
)

type Member struct {
	Key   string
	Value *Value
}
type Value struct {
	Kind    Kind
	Text    string
	Numeric float64
	Bool    bool
	Items   []*Value
	Members []Member
}

func NewObject(members ...Member) *Value {
	value := &Value{Kind: Object}
	for _, member := range members {
		value.Set(member.Key, member.Value)
	}
	return value
}
func NewArray(items ...*Value) *Value       { return &Value{Kind: Array, Items: items} }
func NewString(text string) *Value          { return &Value{Kind: String, Text: text} }
func NewNumber(number float64) *Value       { return &Value{Kind: Number, Numeric: number} }
func NewBool(value bool) *Value             { return &Value{Kind: Boolean, Bool: value} }
func Field(key string, value *Value) Member { return Member{Key: key, Value: value} }
func (v *Value) Get(key string) *Value {
	if v != nil && (v.Kind == Array || v.Kind == String) {
		if key == "length" {
			if v.Kind == Array {
				return NewNumber(float64(len(v.Items)))
			}
			return NewNumber(float64(len([]rune(v.Text))))
		}
		index, err := strconv.ParseUint(key, 10, 32)
		if err != nil || strconv.FormatUint(index, 10) != key {
			return nil
		}
		if v.Kind == Array {
			if index < uint64(len(v.Items)) {
				return v.Items[index]
			}
			return nil
		}
		runes := []rune(v.Text)
		if index < uint64(len(runes)) {
			return NewString(string(runes[index]))
		}
		return nil
	}
	if v != nil && v.Kind == Object {
		for _, member := range v.Members {
			if member.Key == key {
				return member.Value
			}
		}
	}
	return nil
}
func (v *Value) Set(key string, value *Value) {
	if value == nil {
		value = &Value{Kind: Undefined}
	}
	for i := range v.Members {
		if v.Members[i].Key == key {
			v.Members[i].Value = value
			return
		}
	}
	v.Members = append(v.Members, Field(key, value))
}
func (v *Value) Delete(key string) bool {
	for i := range v.Members {
		if v.Members[i].Key == key {
			v.Members = append(v.Members[:i], v.Members[i+1:]...)
			return true
		}
	}
	return false
}
func (v *Value) Clone() *Value {
	return clone(v, map[*Value]*Value{})
}
func clone(v *Value, seen map[*Value]*Value) *Value {
	if v == nil {
		return nil
	}
	if previous := seen[v]; previous != nil {
		return previous
	}
	result := *v
	seen[v] = &result
	result.Items = make([]*Value, len(v.Items))
	for i, item := range v.Items {
		result.Items[i] = clone(item, seen)
	}
	result.Members = make([]Member, len(v.Members))
	for i, member := range v.Members {
		result.Members[i] = Field(member.Key, clone(member.Value, seen))
	}
	return &result
}
func (v *Value) Keys() []string {
	if v == nil {
		return []string{}
	}
	if v.Kind == Array {
		keys := []string{}
		for i, item := range v.Items {
			if item != nil {
				keys = append(keys, strconv.Itoa(i))
			}
		}
		return keys
	}
	if v.Kind == String {
		keys := []string{}
		for i := range []rune(v.Text) {
			keys = append(keys, strconv.Itoa(i))
		}
		return keys
	}
	if v.Kind != Object {
		return []string{}
	}
	indexes, others := []string{}, []string{}
	for _, member := range v.Members {
		integer, err := strconv.ParseUint(member.Key, 10, 32)
		if err == nil && integer < math.MaxUint32 && strconv.FormatUint(integer, 10) == member.Key {
			indexes = append(indexes, member.Key)
		} else {
			others = append(others, member.Key)
		}
	}
	sort.Slice(indexes, func(i, j int) bool {
		left, _ := strconv.ParseUint(indexes[i], 10, 32)
		right, _ := strconv.ParseUint(indexes[j], 10, 32)
		return left < right
	})
	return append(indexes, others...)
}
func Equal(a, b *Value) bool {
	return equal(a, b, map[[2]*Value]bool{})
}
func equal(a, b *Value, seen map[[2]*Value]bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind {
		return false
	}
	if a.Kind == Array || a.Kind == Object {
		pair := [2]*Value{a, b}
		if seen[pair] {
			return true
		}
		seen[pair] = true
	}
	switch a.Kind {
	case Number:
		return math.Float64bits(a.Numeric) == math.Float64bits(b.Numeric) || math.IsNaN(a.Numeric) && math.IsNaN(b.Numeric)
	case Boolean:
		return a.Bool == b.Bool
	case String:
		return a.Text == b.Text
	case Array:
		if len(a.Items) != len(b.Items) {
			return false
		}
		for i := range a.Items {
			if !equal(a.Items[i], b.Items[i], seen) {
				return false
			}
		}
		return true
	case Object:
		if len(a.Members) != len(b.Members) {
			return false
		}
		for _, item := range a.Members {
			if b.Get(item.Key) == nil || !equal(item.Value, b.Get(item.Key), seen) {
				return false
			}
		}
		return true
	default:
		return true
	}
}
func (v *Value) Truthy() bool {
	if v == nil {
		return false
	}
	switch v.Kind {
	case Undefined, Null:
		return false
	case Boolean:
		return v.Bool
	case String:
		return v.Text != ""
	case Number:
		return v.Numeric != 0 && !math.IsNaN(v.Numeric)
	default:
		return true
	}
}
func (v *Value) CoerceString() string {
	if v == nil || v.Kind == Undefined {
		return "undefined"
	}
	switch v.Kind {
	case Null:
		return "null"
	case Boolean:
		return strconv.FormatBool(v.Bool)
	case String:
		return v.Text
	case Number:
		if math.IsNaN(v.Numeric) {
			return "NaN"
		}
		if math.IsInf(v.Numeric, 1) {
			return "Infinity"
		}
		if math.IsInf(v.Numeric, -1) {
			return "-Infinity"
		}
		return FormatNumber(v.Numeric)
	case Array:
		text := ""
		for i, item := range v.Items {
			if i != 0 {
				text += ","
			}
			if item != nil && item.Kind != Null && item.Kind != Undefined {
				text += item.CoerceString()
			}
		}
		return text
	default:
		return "[object Object]"
	}
}

func FormatNumber(n float64) string {
	if n == 0 {
		return "0"
	}
	if raw, err := json.Marshal(n); err == nil {
		return string(raw)
	}
	return strconv.FormatFloat(n, 'g', -1, 64)
}
