package text16

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Fixed follows Number.toFixed's exact binary-value rounding (ties away from
// zero), which differs from fmt's ties-to-even for values such as 1.25.
func Fixed(value float64, digits int) (string, error) {
	if digits < 0 || digits > 100 {
		return "", fmt.Errorf("toFixed() digits argument must be between 0 and 100")
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return JSString(value), nil
	}
	if math.Abs(value) >= 1e21 {
		return FiniteNumberString(value), nil
	}
	negative := value < 0
	ratio := new(big.Rat).SetFloat64(math.Abs(value))
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	numerator := new(big.Int).Mul(ratio.Num(), scale)
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(numerator, ratio.Denom(), remainder)
	if new(big.Int).Lsh(remainder, 1).Cmp(ratio.Denom()) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	text := quotient.String()
	if digits > 0 {
		for len(text) <= digits {
			text = "0" + text
		}
		text = text[:len(text)-digits] + "." + text[len(text)-digits:]
	}
	if negative {
		text = "-" + text
	}
	return text, nil
}

// FiniteNumberString formats a finite float64 as ECMAScript String(number),
// including negative zero and the decimal/exponent cutovers at 1e-6 and 1e21.
// Nonfinite input violates its precondition and panics. Callers keep their own
// NaN/Infinity coercion, JSON-null, or error policy before invoking this helper.
func FiniteNumberString(n float64) string {
	if n == 0 {
		return "0"
	}
	if magnitude := math.Abs(n); magnitude >= 1e-6 && magnitude < 1e21 {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	parts := strings.Split(strconv.FormatFloat(n, 'e', -1, 64), "e")
	exponent, _ := strconv.Atoi(parts[1])
	sign := ""
	if exponent >= 0 {
		sign = "+"
	}
	return parts[0] + "e" + sign + strconv.Itoa(exponent)
}

var decimalNumber = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

// ParseNumber implements ECMAScript String-to-Number only. Callers retain their
// array/object/boolean coercion, finite checks and fallback policies. Invalid
// strings produce NaN; overflow produces signed Infinity; negative zero survives.
func ParseNumber(text string) float64 {
	text = TrimSpace(text)
	if text == "" {
		return 0
	}
	switch text {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(text) >= 2 && text[0] == '0' {
		base := 0
		switch text[1] {
		case 'b', 'B':
			base = 2
		case 'o', 'O':
			base = 8
		case 'x', 'X':
			base = 16
		}
		if base != 0 {
			if len(text) == 2 {
				return math.NaN()
			}
			for _, c := range text[2:] {
				digit := -1
				if c >= '0' && c <= '9' {
					digit = int(c - '0')
				} else if c >= 'a' && c <= 'f' {
					digit = int(c-'a') + 10
				} else if c >= 'A' && c <= 'F' {
					digit = int(c-'A') + 10
				}
				if digit < 0 || digit >= base {
					return math.NaN()
				}
			}
			integer, _ := new(big.Int).SetString(text[2:], base)
			n, _ := integer.Float64()
			return n
		}
	}
	// Gate the lexical grammar before using Go's IEEE-754 decimal rounding:
	// ParseFloat alone accepts non-JS Inf, underscores and hexadecimal floats.
	if !decimalNumber.MatchString(text) {
		return math.NaN()
	}
	n, _ := strconv.ParseFloat(text, 64)
	return n
}
