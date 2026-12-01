// Package domain contains debug record projections, independent of IO and transport.
package domain

import (
	"fmt"
	"math"
	"sort"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Value = j.Value

var (
	U        = j.Value{}
	Null     = j.Value{Kind: j.Null}
	N        = j.Num
	S        = j.Str
	B        = j.Bool
	F        = j.Field
	Coalesce = j.Coalesce
)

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
	if v.Kind != j.String {
		return U
	}
	switch v.Text {
	case "log", "hypothesis", "tool_call", "artifact", "environment", "verification", "span", "note":
		return v
	}
	return U
}

func Required(v Value, k string) bool {
	x := v.Get(k)
	return x.Kind == j.String && strings.TrimSpace(x.Text) != ""
}

func Error(message string) Value { return O(F("error", S(message))) }

func clampIndex(n float64, length int) int {
	if math.IsNaN(n) {
		return 0
	}
	n = math.Trunc(n)
	if n >= float64(length) {
		return length
	}
	if n < 0 {
		n += float64(length)
		if n < 0 {
			return 0
		}
		return int(n)
	}
	return int(n)
}

func Slice(rows []Value, start, end float64) []Value {
	a, b := clampIndex(start, len(rows)), clampIndex(end, len(rows))
	if b < a {
		b = a
	}
	return append([]Value{}, rows[a:b]...)
}

func Limit(rows []Value, limit Value) Value {
	return A(Slice(rows, 0, Number(limit))...)
}

func Tail(rows []Value, limit Value) Value {
	return A(Slice(rows, -Number(limit), float64(len(rows)))...)
}

func TimestampSort(rows []Value) {
	sort.SliceStable(rows, func(a, b int) bool {
		return Number(rows[a].Get("timestamp")) < Number(rows[b].Get("timestamp"))
	})
}

func Sanitize(id Value) (string, error) {
	if id.Kind != j.String || id.Text == "" {
		return "", fmt.Errorf("Invalid id: expected non-empty string")
	}
	s := id.Text
	if strings.Contains(s, "..") || strings.ContainsAny(s, "/\\") {
		return "", fmt.Errorf("Invalid id: %q contains path traversal characters", s)
	}
	return s, nil
}

func Number(v Value) float64 {
	if v.Kind == j.Number {
		return v.Num
	}
	return v.JSNumber()
}

func Project(v Value, keys ...string) Value {
	r := O()
	for _, k := range keys {
		r.Set(k, v.Get(k))
	}
	return r
}
