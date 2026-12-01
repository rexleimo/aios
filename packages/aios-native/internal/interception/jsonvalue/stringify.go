package jsonvalue

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Stringify mirrors JSON.stringify(value, null, indent), with indent clamped to
// 0..10. Object values with Undefined kind are omitted; array slots become null.
func Stringify(v Value, indent int) ([]byte, error) {
	if indent < 0 {
		indent = 0
	}
	if indent > 10 {
		indent = 10
	}
	var out bytes.Buffer
	err := encode(&out, v, indent, 0, make(map[*referenceCell]bool))
	return out.Bytes(), err
}
func encode(out *bytes.Buffer, v Value, indent, depth int, active map[*referenceCell]bool) error {
	if v.reference != nil {
		cell := v.reference
		if active[cell] {
			constructor := "Object"
			if v.Kind == Array {
				constructor = "Array"
			}
			return &CircularError{Constructor: constructor}
		}
		active[cell] = true
		defer delete(active, cell)
	}
	v = v.data()
	switch v.Kind {
	case Undefined:
		return fmt.Errorf("cannot stringify undefined root")
	case Null:
		out.WriteString("null")
	case Boolean:
		if v.Bool {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
	case Number:
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			out.WriteString("null")
		} else {
			out.WriteString(NumberString(v.Num))
		}
	case String:
		b, e := text16.Quote(v.Text)
		if e != nil {
			return e
		}
		out.Write(b)
	case Array, Object:
		open, close := "[", "]"
		if v.Kind == Object {
			open, close = "{", "}"
		}
		out.WriteString(open)
		keys := v.Keys()
		count := 0
		for _, key := range keys {
			x := v.Get(key)
			if x.Kind == Undefined {
				if v.Kind == Object {
					continue
				}
				x = Value{Kind: Null}
			}
			if count > 0 {
				out.WriteByte(',')
			}
			if indent > 0 {
				out.WriteByte('\n')
				out.WriteString(strings.Repeat(" ", indent*(depth+1)))
			}
			if v.Kind == Object {
				b, e := text16.Quote(key)
				if e != nil {
					return e
				}
				out.Write(b)
				out.WriteByte(':')
				if indent > 0 {
					out.WriteByte(' ')
				}
			}
			if e := encode(out, x, indent, depth+1, active); e != nil {
				return e
			}
			count++
		}
		if count > 0 && indent > 0 {
			out.WriteByte('\n')
			out.WriteString(strings.Repeat(" ", indent*depth))
		}
		out.WriteString(close)
	}
	return nil
}
