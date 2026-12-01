package memory

import (
	"encoding/json"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func jsString(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	case bool:
		return strconv.FormatBool(value)
	case json.Number:
		n, _ := value.Float64()
		if math.IsInf(n, 1) {
			return "Infinity"
		}
		if math.IsInf(n, -1) {
			return "-Infinity"
		}
		return text16.FiniteNumberString(n)
	case []any:
		parts := make([]string, len(value))
		for i, item := range value {
			parts[i] = jsString(item)
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}

func jsTruthy(value any) bool {
	switch value := value.(type) {
	case nil:
		return false
	case bool:
		return value
	case string:
		return value != ""
	case json.Number:
		n, _ := value.Float64()
		return n != 0 && !math.IsNaN(n)
	default:
		return true
	}
}

// JavaScript trim includes BOM and excludes NEL; Go's unicode whitespace set
// differs, which matters for existing text and numeric argument validation.
func trim(value string) string {
	return strings.TrimFunc(value, isJSSpace)
}

func isJSSpace(r rune) bool {
	return r == '\u0009' || r == '\u000a' || r == '\u000b' || r == '\u000c' || r == '\u000d' ||
		r == ' ' || r == '\u00a0' || r == '\u1680' || r >= '\u2000' && r <= '\u200a' ||
		r == '\u2028' || r == '\u2029' || r == '\u202f' || r == '\u205f' || r == '\u3000' || r == '\ufeff'
}

func textArgument(value any) string {
	if !jsTruthy(value) {
		return ""
	}
	return trim(jsString(value))
}

func recallLimit(value any, exists bool) int {
	if !exists {
		return 5
	}
	if value == nil || value == false {
		return 20
	}
	if value == true {
		return 1
	}
	raw := trim(jsString(value))
	if raw == "" {
		return 20
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil && (strings.HasPrefix(raw, "0x") || strings.HasPrefix(raw, "0X") || strings.HasPrefix(raw, "0b") || strings.HasPrefix(raw, "0B") || strings.HasPrefix(raw, "0o") || strings.HasPrefix(raw, "0O")) {
		if integer, ok := new(big.Int).SetString(raw, 0); ok {
			n, _ = new(big.Float).SetInt(integer).Float64()
			err = nil
		}
	}
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 5
	}
	if n <= 0 {
		return 20
	}
	if n >= 1e21 || n < 1e-6 {
		// parseInt(String(number)) keeps only the leading integer of exponent
		// notation in the legacy search limit normalizer.
		return int(strconv.FormatFloat(n, 'e', -1, 64)[0] - '0')
	}
	if n < 1 {
		return 20
	}
	return min(100, int(math.Floor(min(n, 100))))
}
