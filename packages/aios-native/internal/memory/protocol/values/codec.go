// Package values defines a tagged JSON value codec for Memo boundary DTOs.
package values

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

type Value struct {
	Tag  string          `json:"t"`
	Data json.RawMessage `json:"v,omitempty"`
}

func tagged(tag string, payload any) (Value, error) {
	raw, err := json.Marshal(payload)
	return Value{Tag: tag, Data: raw}, err
}

func formatFloat(n float64) string {
	if math.IsNaN(n) || math.IsInf(n, 0) || (n == 0 && math.Signbit(n)) {
		return "0x" + fmt.Sprintf("%016x", math.Float64bits(n))
	}
	return strconv.FormatFloat(n, 'g', -1, 64)
}

func parseFloat(raw string) (float64, error) {
	if hex, ok := strings.CutPrefix(raw, "0x"); ok {
		bits, err := strconv.ParseUint(hex, 16, 64)
		if err != nil {
			return 0, err
		}
		return math.Float64frombits(bits), nil
	}
	return strconv.ParseFloat(raw, 64)
}

func Encode(input any) (Value, error) { return encode(input, map[uintptr]bool{}) }

func encode(input any, active map[uintptr]bool) (Value, error) {
	if input == nil {
		return Value{Tag: "null"}, nil
	}
	switch x := input.(type) {
	case bool:
		return tagged("bool", x)
	case string:
		return tagged("string", x)
	case float64:
		return tagged("number", formatFloat(x))
	case float32:
		return tagged("number", formatFloat(float64(x)))
	case json.Number:
		n, err := x.Float64()
		if err != nil {
			return Value{}, err
		}
		return tagged("number", formatFloat(n))
	}
	r := reflect.ValueOf(input)
	switch r.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return tagged("number", formatFloat(float64(r.Int())))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return tagged("number", formatFloat(float64(r.Uint())))
	case reflect.String:
		return tagged("string", r.String())
	case reflect.Pointer:
		if r.IsNil() {
			return Value{Tag: "null"}, nil
		}
		ptr := r.Pointer()
		if active[ptr] {
			return Value{}, fmt.Errorf("circular Memo wire value")
		}
		active[ptr] = true
		defer delete(active, ptr)
		return encode(r.Elem().Interface(), active)
	case reflect.Array, reflect.Slice:
		if r.Kind() == reflect.Slice && r.IsNil() {
			return tagged("array", []Value{})
		}
		if r.Kind() == reflect.Slice && r.Len() > 0 {
			ptr := r.Pointer()
			if active[ptr] {
				return Value{}, fmt.Errorf("circular Memo wire slice")
			}
			active[ptr] = true
			defer delete(active, ptr)
		}
		items := make([]Value, r.Len())
		for i := range items {
			v, err := encode(r.Index(i).Interface(), active)
			if err != nil {
				return Value{}, err
			}
			items[i] = v
		}
		return tagged("array", items)
	case reflect.Map:
		if r.IsNil() {
			return Value{Tag: "null"}, nil
		}
		if r.Type().Key().Kind() != reflect.String {
			return Value{}, fmt.Errorf("unsupported Memo map key type %s", r.Type().Key())
		}
		ptr := r.Pointer()
		if active[ptr] {
			return Value{}, fmt.Errorf("circular Memo wire map")
		}
		active[ptr] = true
		defer delete(active, ptr)
		keys := make([]string, 0, r.Len())
		for _, k := range r.MapKeys() {
			keys = append(keys, k.String())
		}
		slices.Sort(keys)
		entries := make([][2]Value, 0, len(keys))
		for _, k := range keys {
			v, err := encode(r.MapIndex(reflect.ValueOf(k).Convert(r.Type().Key())).Interface(), active)
			if err != nil {
				return Value{}, err
			}
			kv, _ := tagged("string", k)
			entries = append(entries, [2]Value{kv, v})
		}
		return tagged("object", entries)
	case reflect.Struct:
		fields := map[string]any{}
		if err := flattenStruct(r, fields, active); err != nil {
			return Value{}, err
		}
		return encode(fields, active)
	default:
		return Value{}, fmt.Errorf("unsupported Memo wire value %T", input)
	}
}

func flattenStruct(r reflect.Value, out map[string]any, active map[uintptr]bool) error {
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
		if len(tag) > 1 && slices.Contains(tag[1:], "omitempty") && v.IsZero() {
			continue
		}
		if field.Anonymous && tag[0] == "" {
			elem := v
			if elem.Kind() == reflect.Pointer {
				if elem.IsNil() {
					continue
				}
				elem = elem.Elem()
			}
			if elem.Kind() == reflect.Struct {
				if err := flattenStruct(elem, out, active); err != nil {
					return err
				}
				continue
			}
		}
		key := tag[0]
		if key == "" {
			key = field.Name
		}
		out[key] = v.Interface()
	}
	return nil
}

func Decode(input Value) (any, error) {
	switch input.Tag {
	case "null":
		if len(input.Data) != 0 {
			return nil, fmt.Errorf("Memo null value cannot carry data")
		}
		return nil, nil
	case "bool":
		var v bool
		err := json.Unmarshal(input.Data, &v)
		return v, err
	case "string":
		var v string
		err := json.Unmarshal(input.Data, &v)
		return v, err
	case "number":
		var raw string
		if err := json.Unmarshal(input.Data, &raw); err != nil {
			return nil, err
		}
		return parseFloat(raw)
	case "array":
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
		return out, nil
	case "object":
		var entries [][]Value
		if err := json.Unmarshal(input.Data, &entries); err != nil {
			return nil, err
		}
		out := make(map[string]any, len(entries))
		for _, entry := range entries {
			if len(entry) != 2 {
				return nil, fmt.Errorf("Memo object entry requires two fields")
			}
			keyVal, err := Decode(entry[0])
			if err != nil {
				return nil, err
			}
			key, ok := keyVal.(string)
			if !ok {
				return nil, fmt.Errorf("Memo object key must be a string")
			}
			val, err := Decode(entry[1])
			if err != nil {
				return nil, err
			}
			out[key] = val
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported Memo value tag %q", input.Tag)
	}
}
