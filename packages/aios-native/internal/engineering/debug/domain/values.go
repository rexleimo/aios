// Package domain contains debug record projections, independent of IO and transport.
package domain

import (
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"math"
	"slices"
	"sort"
	"strings"
)

type Value = j.Value

var U = j.Value{}
var Null = j.Value{Kind: j.Null}
var N = j.Num
var S = j.Str
var B = j.Bool

func A(items ...Value) Value {
	if len(items) == 0 {
		return Value{Kind: j.Array, Items: make([]Value, 0, 1)}
	}
	return j.Arr(items...)
}
func O(members ...j.Member) Value {
	if len(members) == 0 {
		return Value{Kind: j.Object, Members: make([]j.Member, 0, 1)}
	}
	return j.Obj(members...)
}

var F = j.Field
var Coalesce = j.Coalesce

// Property is an ordinary JavaScript property read. Optional handles ?. reads.
func Property(v Value, k string) Value {
	if v.Nullish() {
		panic(TypeError(fmt.Sprintf("Cannot read properties of %s (reading '%s')", v.JSString(), k)))
	}
	return v.Get(k)
}
func Optional(v Value, k string) Value {
	if v.Nullish() {
		return U
	}
	return v.Get(k)
}
func Equal(a, b Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case j.Undefined, j.Null:
		return true
	case j.Number:
		return a.Num == b.Num
	case j.String:
		return a.Text == b.Text
	case j.Boolean:
		return a.Bool == b.Bool
	}
	return false
}
func IsLevel(v Value) bool {
	if v.Kind != j.String {
		return false
	}
	switch v.Text {
	case "debug", "info", "warn", "error", "fatal":
		return true
	}
	return false
}
func Level(v Value) Value {
	if IsLevel(v) {
		return v
	}
	return U
}
func Kind(v Value) Value {
	if v.Kind == j.String {
		for _, k := range []string{"log", "hypothesis", "tool_call", "artifact", "environment", "verification", "span", "note"} {
			if k == v.Text {
				return v
			}
		}
	}
	return U
}
func Required(v Value, k string) bool {
	x := Property(v, k)
	return x.Kind == j.String && text16.TrimSpace(x.Text) != ""
}
func Error(message string) Value { return O(F("error", S(message))) }
func Must(err error) {
	if err != nil {
		panic(err)
	}
}
func Catch(fn func() Value) (v Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok {
				err = e
			} else {
				panic(r)
			}
		}
	}()
	v = fn()
	return
}
func Lower(v Value, expression string) string {
	if v.Kind != j.String {
		panic(TypeError(fmt.Sprintf("%s.toLowerCase is not a function", expression)))
	}
	return text16.RootLower(v.Text)
}
func index(n float64, length int) int {
	if math.IsNaN(n) {
		return 0
	}
	n = math.Trunc(n)
	if n >= float64(length) {
		return length
	}
	if n < 0 {
		n = math.Trunc(n) + float64(length)
		if n < 0 {
			return 0
		}
		return int(n)
	}
	return int(math.Trunc(n))
}
func Slice(rows []Value, start, end float64) []Value {
	a, b := index(start, len(rows)), index(end, len(rows))
	if b < a {
		b = a
	}
	return append([]Value{}, rows[a:b]...)
}
func Limit(rows []Value, limit Value) Value { return A(Slice(rows, 0, Number(limit))...) }
func Tail(rows []Value, limit Value) Value {
	return A(Slice(rows, -Number(limit), float64(len(rows)))...)
}
func TimestampSort(rows []Value) {
	sort.SliceStable(rows, func(a, b int) bool {
		return Number(Property(rows[a], "timestamp"))-Number(Property(rows[b], "timestamp")) < 0
	})
}
func Sanitize(id Value) string {
	if id.Nullish() {
		_ = Property(id, "includes")
	}
	if id.Kind != j.String && id.Kind != j.Array {
		panic(TypeError("id.includes is not a function"))
	}
	Must(id.CheckCoercion())
	s := id.JSString()
	invalid := false
	if id.Kind == j.Array {
		for _, v := range id.Items {
			if Equal(v, S("..")) || Equal(v, S("/")) || Equal(v, S("\\")) {
				invalid = true
			}
		}
	} else {
		invalid = strings.Contains(s, "..") || strings.ContainsAny(s, "/\\")
	}
	if invalid {
		panic(fmt.Errorf("Invalid id: \"%s\" contains path traversal characters", s))
	}
	return s
}
func Number(v Value) float64 { Must(v.CheckCoercion()); return v.JSNumber() }
func Less(a, b Value) bool {
	if a.Kind == j.String && b.Kind == j.String {
		return slices.Compare(text16.Units(a.Text), text16.Units(b.Text)) < 0
	}
	return Number(a) < Number(b)
}
func AtLeast(a, b Value) bool {
	if a.Kind == j.String && b.Kind == j.String {
		return slices.Compare(text16.Units(a.Text), text16.Units(b.Text)) >= 0
	}
	return Number(a) >= Number(b)
}
func Project(v Value, keys ...string) Value {
	r := O()
	for _, k := range keys {
		r.Set(k, Property(v, k))
	}
	return r
}
