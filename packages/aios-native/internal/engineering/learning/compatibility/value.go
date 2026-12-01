// Package compatibility projects learning values through the canonical ordered
// ECMAScript value and text owners. It does not parse or store a second format.
package compatibility

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	syntax "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Value = j.Value

func V(v any) Value {
	switch x := v.(type) {
	case Value:
		return j.References(x)
	case nil:
		return Value{Kind: j.Null}
	case string:
		return j.Str(x)
	case bool:
		return j.Bool(x)
	case int:
		return j.Num(float64(x))
	case float64:
		return j.Num(x)
	case []Value:
		return j.References(j.Arr(x...))
	case []string:
		r := j.Arr()
		for _, s := range x {
			r.Items = append(r.Items, j.Str(s))
		}
		return j.Reference(r)
	default:
		panic(fmt.Sprintf("unsupported native value %T", v))
	}
}
func O(pairs ...any) Value {
	v := j.Obj()
	for i := 0; i < len(pairs); i += 2 {
		v.Set(pairs[i].(string), V(pairs[i+1]))
	}
	return j.Reference(v)
}
func A(values ...any) Value {
	v := j.Arr()
	for _, x := range values {
		v.Items = append(v.Items, V(x))
	}
	return j.Reference(v)
}
func Spread(values ...Value) Value {
	r := j.Obj()
	for _, v := range values {
		for _, k := range v.Keys() {
			r.Set(k, v.Get(k))
		}
	}
	return j.Reference(r)
}
func Finite(v Value) bool    { return v.Kind == j.Number && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) }
func Unit(v Value) bool      { return Finite(v) && v.Num >= 0 && v.Num <= 1 }
func Integer(v Value) bool   { return Finite(v) && math.Trunc(v.Num) == v.Num }
func Truth(v Value) Value    { return j.First(v, j.Num(0)) }
func Number(v Value) float64 { return Truth(v).JSNumber() }
func Stringify(v Value, indent int) string {
	b, e := j.Stringify(v, indent)
	if e != nil {
		panic(e)
	}
	return string(b)
}
func Parse(b []byte) (Value, error) {
	v, e := j.Parse(b)
	if e != nil {
		var ignored any
		if parseError := json.Unmarshal(b, &ignored); parseError != nil {
			return v, fmt.Errorf("%s", syntax.JSONError(b, parseError))
		}
	}
	return j.References(v), e
}
func Read(file string, fallback Value) Value {
	b, e := os.ReadFile(file)
	if e != nil {
		return fallback
	}
	v, e := Parse(b)
	if e != nil {
		return fallback
	}
	return v
}
func Write(file string, v Value) error {
	if e := os.MkdirAll(filepath.Dir(file), 0755); e != nil {
		return e
	}
	bytes, error := j.Stringify(v, 2)
	if error != nil {
		return error
	}
	return os.WriteFile(file, append(bytes, '\n'), 0644)
}
func Clamp(n, min, max float64) float64 { return math.Min(max, math.Max(min, n)) }
func Contains(a []string, s string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}

type Error struct {
	Name, Code, Message string
	Fields              Value
}

func (e *Error) Error() string { return e.Message }
func (e *Error) PublicFields() Value {
	value := O("name", e.Name, "message", e.Message)
	if e.Code != "" {
		value.Set("code", V(e.Code))
	}
	return Spread(value, e.Fields)
}
func ErrorFields(err error) Value {
	var source interface{ PublicFields() Value }
	if errors.As(err, &source) {
		return source.PublicFields()
	}
	return O("name", "Error", "message", err.Error())
}
func Fail(code, message string) error { return &Error{Name: "Error", Code: code, Message: message} }
func PropertyAccessError(value Value, key string) error {
	return &Error{Name: "TypeError", Message: "Cannot read properties of " + value.JSString() + " (reading '" + key + "')"}
}
