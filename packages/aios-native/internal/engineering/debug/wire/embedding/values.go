package embedding

import (
	"errors"
	"fmt"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"math"
	"reflect"
	"strconv"
	"sync"
)

// Graph is transport identity, not persistence. Canonical jsonvalue still owns
// all JSON parsing/string/number rules. Object Text is unused by that value
// model and carries only ephemeral caller reference tokens here.
type values struct {
	mu       sync.Mutex
	sequence uint64
	nodes    map[string]d.Value
	pointers map[string]string
	sent     map[string]bool
	retired  []d.Value
}

func newValues() *values {
	return &values{nodes: map[string]d.Value{}, pointers: map[string]string{}, sent: map[string]bool{}}
}
func pointer(v d.Value) string {
	var p uintptr
	switch v.Kind {
	case j.Object:
		p = reflect.ValueOf(v.Members).Pointer()
	case j.Array:
		p = reflect.ValueOf(v.Items).Pointer()
	}
	if p == 0 {
		return ""
	}
	return fmt.Sprintf("%d:%x", v.Kind, p)
}
func (v *values) clear() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.nodes = map[string]d.Value{}
	v.pointers = map[string]string{}
	v.sent = map[string]bool{}
	v.retired = nil
}
func (v *values) decode(g d.Value) d.Value { v.mu.Lock(); defer v.mu.Unlock(); return v.unpack(g) }
func (v *values) unpack(g d.Value) d.Value {
	kind := g.Get("kind").Text
	id := g.Get("id").Text
	switch kind {
	case "undefined":
		return d.U
	case "null":
		return d.Null
	case "boolean":
		return d.B(g.Get("value").Bool)
	case "string":
		return d.S(g.Get("value").Text)
	case "number":
		n := g.Get("value")
		if n.Kind == j.Number {
			return n
		}
		switch n.Text {
		case "NaN":
			return d.N(math.NaN())
		case "Infinity":
			return d.N(math.Inf(1))
		case "-Infinity":
			return d.N(math.Inf(-1))
		case "-0":
			return d.N(math.Copysign(0, -1))
		}
	case "ref":
		if x, ok := v.nodes[id]; ok {
			return x
		}
		return d.Value{Kind: j.Object, Text: id, Members: make([]j.Member, 0, 1)}
	case "object", "array", "opaque":
		x := d.Value{Kind: j.Object, Text: id}
		if kind == "array" {
			x.Kind = j.Array
			x.Items = make([]d.Value, len(g.Get("items").Items), max(1, len(g.Get("items").Items)))
		} else {
			x.Members = make([]j.Member, len(g.Get("properties").Items), max(1, len(g.Get("properties").Items)))
		}
		if old, ok := v.nodes[id]; ok {
			v.retired = append(v.retired, old)
		}
		v.nodes[id] = x
		if p := pointer(x); p != "" {
			v.pointers[p] = id
		}
		if kind == "array" {
			for i, c := range g.Get("items").Items {
				x.Items[i] = v.unpack(c)
			}
		} else {
			for i, c := range g.Get("properties").Items {
				x.Members[i] = j.Member{Key: c.Items[0].Text, Value: v.unpack(c.Items[1])}
			}
		}
		v.nodes[id] = x
		return x
	}
	panic(fmt.Errorf("Invalid embedding value graph: %s", kind))
}
func (v *values) current(x d.Value) d.Value {
	v.mu.Lock()
	defer v.mu.Unlock()
	id := x.Text
	if x.Kind != j.Object && x.Kind != j.Array {
		return x
	}
	if id == "" {
		id = v.pointers[pointer(x)]
	}
	if n, ok := v.nodes[id]; ok {
		return n
	}
	return x
}
func (v *values) encode(x d.Value) d.Value { v.mu.Lock(); defer v.mu.Unlock(); return v.pack(x) }
func (v *values) pack(x d.Value) d.Value {
	kind := "undefined"
	switch x.Kind {
	case j.Null:
		kind = "null"
	case j.Boolean:
		kind = "boolean"
	case j.Number:
		kind = "number"
	case j.String:
		kind = "string"
	case j.Array:
		kind = "array"
	case j.Object:
		kind = "object"
	}
	r := d.O(d.F("kind", d.S(kind)))
	switch x.Kind {
	case j.Boolean:
		r.Set("value", d.B(x.Bool))
	case j.String:
		r.Set("value", d.S(x.Text))
	case j.Number:
		if math.IsNaN(x.Num) || math.IsInf(x.Num, 0) || x.Num == 0 && math.Signbit(x.Num) {
			text := j.NumberString(x.Num)
			if x.Num == 0 {
				text = "-0"
			}
			r.Set("value", d.S(text))
		} else {
			r.Set("value", x)
		}
	case j.Array, j.Object:
		id := x.Text
		if id == "" {
			id = v.pointers[pointer(x)]
		}
		if id == "" {
			v.sequence++
			id = "g:" + strconv.FormatUint(v.sequence, 10)
			v.nodes[id] = x
			if p := pointer(x); p != "" {
				v.pointers[p] = id
			}
		}
		if len(id) > 2 && id[:2] == "n:" || v.sent[id] {
			return d.O(d.F("kind", d.S("ref")), d.F("id", d.S(id)))
		}
		v.sent[id] = true
		r.Set("id", d.S(id))
		if x.Kind == j.Array {
			items := []d.Value{}
			for _, c := range x.Items {
				items = append(items, v.pack(c))
			}
			r.Set("items", d.A(items...))
		} else {
			props := []d.Value{}
			for _, k := range x.Keys() {
				props = append(props, d.A(d.S(k), v.pack(x.Get(k))))
			}
			r.Set("properties", d.A(props...))
		}
	}
	return r
}
func errorValue(err error) d.Value {
	if err == nil {
		return d.U
	}
	var e *d.Exception
	if errors.As(err, &e) {
		r := d.O(d.F("name", d.S(e.Name)), d.F("message", d.S(e.Message)))
		if e.Reference != "" {
			r.Set("reference", d.S(e.Reference))
		}
		if e.Code != "" {
			r.Set("code", d.S(e.Code))
			r.Set("path", d.S(e.Path))
			r.Set("syscall", d.S(e.Syscall))
			r.Set("errno", d.N(float64(e.Errno)))
		}
		return r
	}
	return d.O(d.F("name", d.S("Error")), d.F("message", d.S(err.Error())))
}
func callerError(v d.Value) error {
	if v.Kind == j.Undefined {
		return nil
	}
	return &d.Exception{Name: v.Get("name").Text, Message: v.Get("message").Text, Reference: v.Get("reference").Text, Code: v.Get("code").Text}
}
