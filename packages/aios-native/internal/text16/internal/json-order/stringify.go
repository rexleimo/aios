package jsonorder

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"time"
)

type Codecs struct {
	Quote  func(string) ([]byte, error)
	Number func(float64) string
}

// Stringify requires explicit ordering for objects. Go maps have no JS insertion
// history; callers may explicitly project a native DTO before using this API.
func Stringify(value any, codecs Codecs) ([]byte, bool, error) {
	active := map[uintptr]bool{}
	var encode func(any, bool) ([]byte, bool, error)
	encode = func(v any, array bool) ([]byte, bool, error) {
		if v == nil {
			return []byte("null"), true, nil
		}
		switch x := v.(type) {
		case Undefined, Handle:
			if array {
				return []byte("null"), true, nil
			}
			return nil, false, nil
		case BigInt:
			return nil, false, &Error{Name: "TypeError", Message: "Do not know how to serialize a BigInt"}
		case string:
			b, err := codecs.Quote(x)
			return b, true, err
		case bool:
			if x {
				return []byte("true"), true, nil
			}
			return []byte("false"), true, nil
		case float64:
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return []byte("null"), true, nil
			}
			return []byte(codecs.Number(x)), true, nil
		case float32:
			return encode(float64(x), array)
		case json.Number:
			n, _ := x.Float64()
			return encode(n, array)
		case Date:
			if math.IsNaN(x.Milliseconds) || math.IsInf(x.Milliseconds, 0) || math.Abs(x.Milliseconds) > 8640000000000000 {
				return []byte("null"), true, nil
			}
			t := time.UnixMilli(int64(x.Milliseconds)).UTC()
			year := fmt.Sprintf("%04d", t.Year())
			if t.Year() < 0 {
				year = fmt.Sprintf("-%06d", -t.Year())
			} else if t.Year() > 9999 {
				year = fmt.Sprintf("+%06d", t.Year())
			}
			return encode(year+t.Format("-01-02T15:04:05.000Z"), array)
		case Map, Set:
			return []byte("{}"), true, nil
		case *Object:
			if x == nil {
				return []byte("null"), true, nil
			}
			ptr := reflect.ValueOf(x).Pointer()
			if active[ptr] {
				return nil, false, &Error{Name: "TypeError", Message: "Converting circular structure to JSON"}
			}
			active[ptr] = true
			defer delete(active, ptr)
			parts := [][]byte{}
			for _, field := range x.Entries() {
				b, ok, err := encode(field.Value, false)
				if err != nil {
					return nil, false, err
				}
				if !ok {
					continue
				}
				key, err := codecs.Quote(field.Key)
				if err != nil {
					return nil, false, err
				}
				parts = append(parts, append(append(key, ':'), b...))
			}
			return join(parts, '{', '}'), true, nil
		}
		r := reflect.ValueOf(v)
		switch r.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return encode(float64(r.Int()), array)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			return encode(float64(r.Uint()), array)
		case reflect.Array, reflect.Slice:
			ptr := uintptr(0)
			if r.Kind() == reflect.Slice && !r.IsNil() {
				ptr = r.Pointer()
				if active[ptr] {
					return nil, false, &Error{Name: "TypeError", Message: "Converting circular structure to JSON"}
				}
				active[ptr] = true
				defer delete(active, ptr)
			}
			parts := [][]byte{}
			for i := 0; i < r.Len(); i++ {
				b, _, err := encode(r.Index(i).Interface(), true)
				if err != nil {
					return nil, false, err
				}
				parts = append(parts, b)
			}
			return join(parts, '[', ']'), true, nil
		case reflect.Struct:
			o := New()
			typ := r.Type()
			for i := 0; i < r.NumField(); i++ {
				f := typ.Field(i)
				if f.PkgPath != "" {
					continue
				}
				tag := strings.Split(f.Tag.Get("json"), ",")
				if tag[0] == "-" {
					continue
				}
				key := tag[0]
				if key == "" {
					key = f.Name
				}
				field := r.Field(i)
				if len(tag) > 1 && tag[1] == "omitempty" && field.IsZero() {
					continue
				}
				o.Set(key, field.Interface())
			}
			return encode(o, array)
		case reflect.Pointer:
			if r.IsNil() {
				return []byte("null"), true, nil
			}
			return encode(r.Elem().Interface(), array)
		case reflect.Map:
			return nil, false, &Error{Name: "TypeError", Message: "JSON.stringify requires ordered object properties; ordinary Go maps carry no insertion order"}
		default:
			return nil, false, &Error{Name: "TypeError", Message: "unsupported JSON.stringify value"}
		}
	}
	return encode(value, false)
}
func join(parts [][]byte, left, right byte) []byte {
	out := []byte{left}
	for i, part := range parts {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, part...)
	}
	return append(out, right)
}
