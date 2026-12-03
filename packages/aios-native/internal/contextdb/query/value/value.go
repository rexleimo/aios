package value

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
)

func JSONError(_ []byte, err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func parseNumber(s string) float64 {
	// Legacy JSON records can carry a BOM inside a quoted numeric field.
	s = strings.TrimFunc(s, func(r rune) bool { return r == '\ufeff' || unicode.IsSpace(r) })
	if s == "" {
		return 0
	}
	if len(s) > 2 && s[0] == '0' && strings.ContainsRune("xXbBoO", rune(s[1])) {
		if n, err := strconv.ParseInt(s, 0, 64); err == nil {
			return float64(n)
		}
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil && !math.IsInf(n, 0) {
		return math.NaN()
	}
	return n
}

func formatFloat(n float64) string {
	if n == 0 {
		return "0"
	}
	if math.Trunc(n) == n && math.Abs(n) < 1e15 {
		return strconv.FormatInt(int64(n), 10)
	}
	return strconv.FormatFloat(n, 'g', -1, 64)
}

type R = contextdb.Record
type undefined struct{}

func Field(r R, k string) any {
	if v, ok := r[k]; ok {
		return v
	}
	return undefined{}
}
func Nullish(v any) bool {
	if v == nil {
		return true
	}
	_, ok := v.(undefined)
	return ok
}
func Object(v any) R { r, _ := v.(map[string]any); return r }
func Clone(r R) R {
	out := R{}
	for k, v := range r {
		out[k] = v
	}
	return out
}
func Pick(r R, keys ...string) R {
	out := R{}
	for _, k := range keys {
		if v, ok := r[k]; ok {
			out[k] = v
		}
	}
	return out
}
func Numeric(v any) bool {
	switch v.(type) {
	case float64, float32, int, int64, json.Number, interface{ Float64() float64 }:
		return true
	}
	return false
}
func Number(v any) float64 {
	if Nullish(v) {
		if v == nil {
			return 0
		}
		return math.NaN()
	}
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case interface{ Float64() float64 }:
		return x.Float64()
	case json.Number:
		n, err := strconv.ParseFloat(string(x), 64)
		if err != nil && !math.IsInf(n, 0) {
			return math.NaN()
		}
		return n
	case bool:
		if x {
			return 1
		}
		return 0
	}
	return parseNumber(String(v))
}
func Finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }
func Truth(v any) bool {
	if Nullish(v) {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x != ""
	case Text:
		return len(x) > 0
	}
	if Numeric(v) {
		n := Number(v)
		return n != 0 && !math.IsNaN(n)
	}
	return true
}
func Or(v, other any) any {
	if Truth(v) {
		return v
	}
	return other
}
func Coalesce(v, other any) any {
	if Nullish(v) {
		return other
	}
	return v
}
func String(v any) string {
	switch x := v.(type) {
	case undefined:
		return "undefined"
	case nil:
		return "null"
	case string:
		return x
	case Text:
		return x.String()
	case bool:
		if x {
			return "true"
		}
		return "false"
	case []any:
		return Join(x, ",")
	case []string:
		return strings.Join(x, ",")
	case map[string]any:
		return "[object Object]"
	}
	if Numeric(v) {
		n := Number(v)
		if math.IsNaN(n) {
			return "NaN"
		}
		if math.IsInf(n, 1) {
			return "Infinity"
		}
		if math.IsInf(n, -1) {
			return "-Infinity"
		}
		return formatFloat(n)
	}
	return fmt.Sprint(v)
}
func List(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out
	}
	return []any{}
}
func Join(v any, sep string) string {
	out := []string{}
	for _, item := range List(v) {
		s := ""
		if !Nullish(item) {
			s = String(item)
		}
		out = append(out, s)
	}
	return strings.Join(out, sep)
}
func Unique(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range values {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
func Refs(v any) []string {
	if s, ok := v.(string); ok {
		v = []string{s}
	}
	out := []string{}
	for _, raw := range List(v) {
		if s, ok := raw.(string); ok {
			if s = TrimString(s); s != "" {
				out = append(out, s)
			}
		}
	}
	out = Unique(out)
	sort.SliceStable(out, func(i, j int) bool { return UnitCompare(out[i], out[j]) < 0 })
	return out
}
func Strings(v any) []string {
	out := []string{}
	for _, raw := range List(v) {
		out = append(out, String(raw))
	}
	return out
}

// LimitNumber retains request arithmetic in the ECMAScript Number domain until
// the SQL adapter applies its own binding policy or an actual slice is bounded.
func LimitNumber(r R, key string, fallback, cap float64) float64 {
	v := r[key]
	n := Number(v)
	if !Numeric(v) || !Truth(v) || !Finite(n) {
		return fallback
	}
	n = math.Max(1, math.Floor(n))
	if cap > 0 {
		n = math.Min(n, cap)
	}
	return n
}
func Limit(r R, key string, fallback, cap int) int {
	n := LimitNumber(r, key, float64(fallback), float64(cap))
	if n >= float64(math.MaxInt) {
		return math.MaxInt
	}
	return int(n)
}
func TakeNumber[T any](rows []T, n float64) []T {
	if math.IsNaN(n) || n <= 0 {
		return rows[:0]
	}
	if n < float64(len(rows)) {
		return rows[:int(n)]
	}
	return rows
}
func Take[T any](rows []T, n int) []T {
	if n < 0 {
		n = 0
	}
	if n < len(rows) {
		return rows[:n]
	}
	return rows
}
func Last(rows []R) R {
	if len(rows) == 0 {
		return nil
	}
	return rows[len(rows)-1]
}
