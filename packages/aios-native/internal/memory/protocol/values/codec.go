// Package values defines the versioned lossless Memo boundary value format.
// Every value is tagged, so user property names cannot collide with metadata.
package values

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Value struct {
	Tag  string          `json:"t"`
	Data json.RawMessage `json:"v,omitempty"`
}

func value(tag string, payload any) (Value, error) {
	raw, err := json.Marshal(payload)
	return Value{tag, raw}, err
}
func bits(n float64) string { return fmt.Sprintf("%016x", math.Float64bits(n)) }
func encodeString(text string) string {
	units := text16.Units(text)
	raw := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(raw[i*2:], u)
	}
	return base64.StdEncoding.EncodeToString(raw)
}
func decodeString(raw string) (string, error) {
	data, err := base64.StdEncoding.Strict().DecodeString(raw)
	if err != nil {
		return "", err
	}
	if len(data)%2 != 0 {
		return "", fmt.Errorf("Memo UTF-16 payload has odd byte count")
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[i*2:])
	}
	return text16.FromUnits(units), nil
}
func Encode(input any) (Value, error) { return encode(input, map[uintptr]bool{}) }
func encode(input any, active map[uintptr]bool) (Value, error) {
	if input == nil {
		return Value{Tag: "null"}, nil
	}
	switch x := input.(type) {
	case text16.Undefined:
		return Value{Tag: "undefined"}, nil
	case bool:
		return value("bool", x)
	case string:
		return value("string", encodeString(x))
	case text16.BigInt:
		return value("bigint", string(x))
	case float64:
		return value("number", bits(x))
	case float32:
		return value("number", bits(float64(x)))
	case json.Number:
		n, err := x.Float64()
		if err != nil {
			return Value{}, err
		}
		return value("number", bits(n))
	case text16.Date:
		return value("date", bits(x.Milliseconds))
	case text16.Handle:
		return value("handle", []string{x.Kind, x.ID})
	case *text16.ValueError:
		if x == nil {
			return Value{Tag: "null"}, nil
		}
		pointer := reflect.ValueOf(x).Pointer()
		if active[pointer] {
			return Value{}, &text16.ValueError{Name: "TypeError", Message: "Converting circular structure to JSON"}
		}
		active[pointer] = true
		defer delete(active, pointer)
		own := x.Own
		if own == nil {
			own = text16.Ordered()
		}
		encoded, err := encode(own, active)
		if err != nil {
			return Value{}, err
		}
		return value("error", struct {
			Name    string `json:"name"`
			Message string `json:"message"`
			Own     Value  `json:"own"`
		}{x.Name, x.Message, encoded})
	case text16.Vector:
		return value("vector", []string{x.Kind, base64.StdEncoding.EncodeToString(x.Bytes)})
	case text16.JSMap:
		entries := make([][2]Value, len(x.Entries))
		for i, entry := range x.Entries {
			for j, item := range entry {
				v, err := encode(item, active)
				if err != nil {
					return Value{}, err
				}
				entries[i][j] = v
			}
		}
		return value("map", entries)
	case text16.JSSet:
		items := make([]Value, len(x.Values))
		for i, item := range x.Values {
			v, err := encode(item, active)
			if err != nil {
				return Value{}, err
			}
			items[i] = v
		}
		return value("set", items)
	case *text16.Object:
		if x == nil {
			return Value{Tag: "null"}, nil
		}
		pointer := reflect.ValueOf(x).Pointer()
		if active[pointer] {
			return Value{}, &text16.ValueError{Name: "TypeError", Message: "Converting circular structure to JSON"}
		}
		active[pointer] = true
		defer delete(active, pointer)
		entries := make([][2]Value, 0, len(x.Fields))
		for _, field := range x.Entries() {
			v, err := encode(field.Value, active)
			if err != nil {
				return Value{}, err
			}
			key, _ := value("string", encodeString(field.Key))
			entries = append(entries, [2]Value{key, v})
		}
		return value("object", entries)
	}
	r := reflect.ValueOf(input)
	switch r.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value("number", bits(float64(r.Int())))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return value("number", bits(float64(r.Uint())))
	case reflect.String:
		return value("string", encodeString(r.String()))
	case reflect.Pointer:
		if r.IsNil() {
			return Value{Tag: "null"}, nil
		}
		return encode(r.Elem().Interface(), active)
	case reflect.Array, reflect.Slice:
		if r.Kind() == reflect.Slice && !r.IsNil() {
			pointer := r.Pointer()
			if active[pointer] {
				return Value{}, &text16.ValueError{Name: "TypeError", Message: "Converting circular structure to JSON"}
			}
			active[pointer] = true
			defer delete(active, pointer)
		}
		items := make([]Value, r.Len())
		for i := range items {
			v, err := encode(r.Index(i).Interface(), active)
			if err != nil {
				return Value{}, err
			}
			items[i] = v
		}
		return value("array", items)
	case reflect.Struct:
		o := text16.Ordered()
		typ := r.Type()
		for i := 0; i < r.NumField(); i++ {
			field := typ.Field(i)
			if field.PkgPath != "" {
				continue
			}
			tag := strings.Split(field.Tag.Get("json"), ",")
			if tag[0] == "-" {
				continue
			}
			v := r.Field(i)
			if len(tag) > 1 && tag[1] == "omitempty" && v.IsZero() {
				continue
			}
			key := tag[0]
			if key == "" {
				key = field.Name
			}
			if field.Anonymous && tag[0] == "" {
				nested, err := encode(v.Interface(), active)
				if err != nil {
					return Value{}, err
				}
				decoded, err := Decode(nested)
				if err != nil {
					return Value{}, err
				}
				object, ok := decoded.(*text16.Object)
				if !ok {
					return Value{}, fmt.Errorf("Memo embedded DTO must be an object")
				}
				for _, f := range object.Entries() {
					o.Set(f.Key, f.Value)
				}
			} else {
				o.Set(key, v.Interface())
			}
		}
		return encode(o, active)
	case reflect.Map:
		return Value{}, fmt.Errorf("Memo wire requires explicit ordering for object projections")
	default:
		return Value{}, fmt.Errorf("unsupported Memo wire value %T", input)
	}
}
func Decode(input Value) (any, error) {
	if input.Tag == "null" || input.Tag == "undefined" {
		if len(input.Data) != 0 {
			return nil, fmt.Errorf("Memo %s value cannot carry data", input.Tag)
		}
		if input.Tag == "null" {
			return nil, nil
		}
		return text16.Undefined{}, nil
	}
	switch input.Tag {
	case "error":
		var failure struct {
			Name    string `json:"name"`
			Message string `json:"message"`
			Own     Value  `json:"own"`
		}
		if err := json.Unmarshal(input.Data, &failure); err != nil {
			return nil, err
		}
		raw, err := Decode(failure.Own)
		if err != nil {
			return nil, err
		}
		own, ok := raw.(*text16.Object)
		if !ok {
			return nil, fmt.Errorf("Memo error own properties require an object")
		}
		return &text16.ValueError{Name: failure.Name, Message: failure.Message, Own: own}, nil
	case "bool":
		var v bool
		err := json.Unmarshal(input.Data, &v)
		return v, err
	case "string", "bigint", "number", "date":
		var raw string
		if err := json.Unmarshal(input.Data, &raw); err != nil {
			return nil, err
		}
		switch input.Tag {
		case "string":
			return decodeString(raw)
		case "bigint":
			if !validBigInt(raw) {
				return nil, fmt.Errorf("invalid Memo BigInt")
			}
			return text16.BigInt(raw), nil
		}
		if len(raw) != 16 {
			return nil, fmt.Errorf("Memo number requires sixteen hex digits")
		}
		n, err := strconv.ParseUint(raw, 16, 64)
		if err != nil {
			return nil, err
		}
		v := math.Float64frombits(n)
		if input.Tag == "date" {
			return text16.Date{Milliseconds: v}, nil
		}
		return v, nil
	case "handle", "vector":
		var pair []string
		if err := json.Unmarshal(input.Data, &pair); err != nil {
			return nil, err
		}
		if len(pair) != 2 {
			return nil, fmt.Errorf("Memo %s requires two fields", input.Tag)
		}
		if input.Tag == "handle" {
			if pair[0] == "" || pair[1] == "" {
				return nil, fmt.Errorf("empty Memo handle")
			}
			return text16.Handle{Kind: pair[0], ID: pair[1]}, nil
		}
		raw, err := base64.StdEncoding.Strict().DecodeString(pair[1])
		if err != nil {
			return nil, err
		}
		return text16.Vector{Kind: pair[0], Bytes: raw}, nil
	case "array", "set":
		var items []Value
		if err := json.Unmarshal(input.Data, &items); err != nil {
			return nil, err
		}
		out := make([]any, len(items))
		for i, item := range items {
			v, err := Decode(item)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		if input.Tag == "set" {
			return text16.JSSet{Values: out}, nil
		}
		return out, nil
	case "object", "map":
		var entries [][]Value
		if err := json.Unmarshal(input.Data, &entries); err != nil {
			return nil, err
		}
		object := text16.Ordered()
		mapped := text16.JSMap{Entries: [][2]any{}}
		for _, entry := range entries {
			if len(entry) != 2 {
				return nil, fmt.Errorf("Memo %s entry requires two fields", input.Tag)
			}
			key, err := Decode(entry[0])
			if err != nil {
				return nil, err
			}
			v, err := Decode(entry[1])
			if err != nil {
				return nil, err
			}
			if input.Tag == "map" {
				mapped.Entries = append(mapped.Entries, [2]any{key, v})
			} else {
				key, ok := key.(string)
				if !ok {
					return nil, fmt.Errorf("Memo object key must be a string")
				}
				object.Set(key, v)
			}
		}
		if input.Tag == "map" {
			return mapped, nil
		}
		return object, nil
	default:
		return nil, fmt.Errorf("unsupported Memo value tag %q", input.Tag)
	}
}
func validBigInt(raw string) bool {
	if strings.HasPrefix(raw, "-") {
		raw = raw[1:]
	}
	if raw == "" {
		return false
	}
	if len(raw) > 1 && raw[0] == '0' {
		return false
	}
	for _, char := range raw {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}
