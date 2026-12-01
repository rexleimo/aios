package jsonorder

import (
	"encoding/json"
	"math"
	"math/big"
	"reflect"
	"strings"
)

func String(v any, finite func(float64) string) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case Undefined:
		return "undefined"
	case string:
		return x
	case BigInt:
		return string(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case json.Number:
		n, _ := x.Float64()
		return String(n, finite)
	case float64:
		if math.IsNaN(x) {
			return "NaN"
		}
		if math.IsInf(x, 1) {
			return "Infinity"
		}
		if math.IsInf(x, -1) {
			return "-Infinity"
		}
		return finite(x)
	case float32:
		return String(float64(x), finite)
	case Map:
		return "[object Map]"
	case Set:
		return "[object Set]"
	case *Object:
		return "[object Object]"
	}
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return String(float64(r.Int()), finite)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return String(float64(r.Uint()), finite)
	case reflect.Array, reflect.Slice:
		parts := make([]string, r.Len())
		for i := 0; i < r.Len(); i++ {
			value := r.Index(i).Interface()
			if value == nil {
				continue
			}
			if _, ok := value.(Undefined); ok {
				continue
			}
			parts[i] = String(value, finite)
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil, Undefined:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case BigInt:
		n, ok := new(big.Int).SetString(string(x), 10)
		return !ok || n.Sign() != 0
	case json.Number:
		n, _ := x.Float64()
		return n != 0 && !math.IsNaN(n)
	case float64:
		return x != 0 && !math.IsNaN(x)
	case float32:
		return x != 0 && !math.IsNaN(float64(x))
	}
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return r.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return r.Uint() != 0
	}
	return true
}
func Number(v any, finite func(float64) string, parse func(string) float64) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case Undefined:
		return math.NaN()
	case bool:
		if x {
			return 1
		}
		return 0
	case BigInt:
		n, ok := new(big.Int).SetString(string(x), 10)
		if !ok {
			return math.NaN()
		}
		out, _ := new(big.Float).SetInt(n).Float64()
		return out
	case float64:
		return x
	case float32:
		return float64(x)
	case json.Number:
		n, _ := x.Float64()
		return n
	}
	return parse(String(v, finite))
}
