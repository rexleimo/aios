// Package compatibility provides lightweight JSON value helpers for learning
// built directly on internal/engineering/workflow/plan.Value.
package compatibility

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type Value = p.Value

func V(v any) Value {
	switch x := v.(type) {
	case Value:
		return p.Clone(x)
	case nil:
		return p.Null()
	case string:
		return p.Str(x)
	case bool:
		return p.Bool(x)
	case int:
		return p.Num(float64(x))
	case float64:
		return p.Num(x)
	case []Value:
		out := p.Arr()
		for _, item := range x {
			out.Items = append(out.Items, p.Clone(item))
		}
		return out
	case []string:
		r := p.Arr()
		for _, s := range x {
			r.Items = append(r.Items, p.Str(s))
		}
		return r
	default:
		panic(fmt.Sprintf("unsupported native value %T", v))
	}
}

func O(pairs ...any) Value {
	v := p.Obj()
	for i := 0; i < len(pairs); i += 2 {
		v.Set(pairs[i].(string), V(pairs[i+1]))
	}
	return v
}

func A(values ...any) Value {
	v := p.Arr()
	for _, x := range values {
		v.Items = append(v.Items, V(x))
	}
	return v
}

func Spread(values ...Value) Value {
	r := p.Obj()
	for _, v := range values {
		for _, k := range v.Keys() {
			r.Set(k, v.Get(k))
		}
	}
	return r
}

func Finite(v Value) bool {
	return v.Kind == p.NumberKind && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0)
}
func Unit(v Value) bool    { return Finite(v) && v.Num >= 0 && v.Num <= 1 }
func Integer(v Value) bool { return Finite(v) && math.Trunc(v.Num) == v.Num }

func Fixed(value float64, digits int) string {
	return strconv.FormatFloat(value, 'f', digits, 64)
}

func Stringify(v Value, indent int) string {
	b, e := p.Stringify(v, indent)
	if e != nil {
		panic(e)
	}
	return string(b)
}

func Parse(b []byte) (Value, error) {
	return p.Parse(b)
}

func Write(file string, v Value) error {
	if e := os.MkdirAll(filepath.Dir(file), 0755); e != nil {
		return e
	}
	raw, err := p.Stringify(v, 2)
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(raw, '\n'), 0644)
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
