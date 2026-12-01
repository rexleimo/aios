// Package jsonvalue implements ordered JSON values with ECMAScript enumeration,
// number serialization and UTF-16 strings. RawJSON preserves parsed wire tokens.
package jsonvalue

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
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
	Value Value
}
type Value struct {
	Kind      Kind
	Bool      bool
	Num       float64
	Text      string
	Items     []Value
	Members   []Member
	raw       []byte
	reference *referenceCell
}

func Str(s string) Value       { return Value{Kind: String, Text: s} }
func Num(n float64) Value      { return Value{Kind: Number, Num: n} }
func Bool(b bool) Value        { return Value{Kind: Boolean, Bool: b} }
func Arr(items ...Value) Value { return Value{Kind: Array, Items: items} }
func Obj(members ...Member) Value {
	v := Value{Kind: Object}
	for _, m := range members {
		v.Set(m.Key, m.Value)
	}
	return v
}
func Field(key string, value Value) Member { return Member{key, value} }
func (v Value) Get(key string) Value {
	v = v.data()
	if v.Kind == Object {
		for _, m := range v.Members {
			if m.Key == key {
				return m.Value.View()
			}
		}
	}
	if v.Kind == Array {
		if key == "length" {
			return Num(float64(len(v.Items)))
		}
		if i, ok := index(key); ok && uint64(i) < uint64(len(v.Items)) {
			return v.Items[i].View()
		}
	}
	if v.Kind == String {
		u := text16.Units(v.Text)
		if key == "length" {
			return Num(float64(len(u)))
		}
		if i, ok := index(key); ok && uint64(i) < uint64(len(u)) {
			return Str(text16.FromUnits(u[i : i+1]))
		}
	}
	return Value{}
}
func (v *Value) Set(key string, value Value) {
	if v.reference != nil {
		cell := v.reference
		current := cell.value
		current.Set(key, value)
		cell.value = current
		*v = current
		v.reference = cell
		return
	}
	v.raw = nil
	v.Members = append([]Member(nil), v.Members...)
	for i := range v.Members {
		if v.Members[i].Key == key {
			v.Members[i].Value = value
			return
		}
	}
	v.Members = append(v.Members, Member{key, value})
}
func index(key string) (uint32, bool) {
	n, err := strconv.ParseUint(key, 10, 32)
	return uint32(n), err == nil && n < math.MaxUint32 && strconv.FormatUint(n, 10) == key
}
func (v Value) Keys() []string {
	v = v.data()
	keys := []string{}
	if v.Kind == Array {
		for i := range v.Items {
			keys = append(keys, strconv.Itoa(i))
		}
		return keys
	}
	if v.Kind == String {
		for i := range text16.Units(v.Text) {
			keys = append(keys, strconv.Itoa(i))
		}
		return keys
	}
	if v.Kind != Object {
		return keys
	}
	var numeric []string
	for _, m := range v.Members {
		if _, ok := index(m.Key); ok {
			numeric = append(numeric, m.Key)
		} else {
			keys = append(keys, m.Key)
		}
	}
	sort.Slice(numeric, func(i, j int) bool { a, _ := index(numeric[i]); b, _ := index(numeric[j]); return a < b })
	return append(numeric, keys...)
}
func (v Value) RawJSON() ([]byte, error) {
	if v.reference != nil {
		return Stringify(v, 0)
	}
	if v.raw != nil {
		return append([]byte(nil), v.raw...), nil
	}
	return Stringify(v, 0)
}
func (v Value) MarshalJSON() ([]byte, error) { return Stringify(v, 0) }
func (v Value) Truthy() bool {
	switch v.Kind {
	case Undefined, Null:
		return false
	case Boolean:
		return v.Bool
	case Number:
		return v.Num != 0 && !math.IsNaN(v.Num)
	case String:
		return v.Text != ""
	default:
		return true
	}
}
func (v Value) Nullish() bool { return v.Kind == Undefined || v.Kind == Null }
func First(values ...Value) Value {
	for _, v := range values {
		if v.Truthy() {
			return v
		}
	}
	if len(values) > 0 {
		return values[len(values)-1]
	}
	return Value{}
}
func Coalesce(values ...Value) Value {
	for _, v := range values {
		if !v.Nullish() {
			return v
		}
	}
	return Value{}
}
func (v Value) JSString() string {
	v = v.data()
	switch v.Kind {
	case Undefined:
		return "undefined"
	case Null:
		return "null"
	case Boolean:
		if v.Bool {
			return "true"
		}
		return "false"
	case String:
		return v.Text
	case Number:
		return NumberString(v.Num)
	case Object:
		return "[object Object]"
	case Array:
		parts := make([]string, len(v.Items))
		for i, x := range v.Items {
			if !x.Nullish() {
				parts[i] = x.JSString()
			}
		}
		return strings.Join(parts, ",")
	}
	return ""
}

// CheckCoercion reports ToPrimitive failures possible in JSON-origin values.
// Own non-callable toString fields shadow Object.prototype.toString. JSON has no
// functions, so neither such a field nor valueOf can produce a primitive.
func (v Value) CheckCoercion() error {
	v = v.data()
	if v.Kind == Object {
		for _, m := range v.Members {
			if m.Key == "toString" {
				return fmt.Errorf("Cannot convert object to primitive value")
			}
		}
	}
	if v.Kind == Array {
		for _, x := range v.Items {
			if !x.Nullish() {
				if e := x.CheckCoercion(); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

func (v Value) JSNumber() float64 {
	switch v.Kind {
	case Undefined:
		return math.NaN()
	case Null:
		return 0
	case Number:
		return v.Num
	case Boolean:
		if v.Bool {
			return 1
		}
		return 0
	default:
		return text16.ParseNumber(v.JSString())
	}
}
func NumberString(n float64) string {
	if math.IsNaN(n) {
		return "NaN"
	}
	if math.IsInf(n, 1) {
		return "Infinity"
	}
	if math.IsInf(n, -1) {
		return "-Infinity"
	}
	return text16.FiniteNumberString(n)
}
func IsSpace(u uint16) bool {
	return text16.IsSpace(rune(u))
}
func Trim(s string) string {
	return text16.TrimSpace(s)
}
func (v Value) RequireObject() error {
	if v.Kind != Object && v.Kind != Array {
		return fmt.Errorf("interception request must be an object")
	}
	return nil
}
