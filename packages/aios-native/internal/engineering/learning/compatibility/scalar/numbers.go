package scalar

import (
	"math"
	"math/big"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Value = j.Value

// Fixed implements Number.toFixed for the fixed precision used by learning
// presentation. Decimal ties round away from zero on the exact binary64 value.
func Fixed(n float64, digits int) string {
	if math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) >= 1e21 {
		return j.NumberString(n)
	}
	negative := n < 0
	r := new(big.Rat).SetFloat64(math.Abs(n))
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	numerator := new(big.Int).Mul(r.Num(), scale)
	q, rem := new(big.Int), new(big.Int)
	q.QuoRem(numerator, r.Denom(), rem)
	if new(big.Int).Lsh(rem, 1).Cmp(r.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	s := q.String()
	if digits > 0 {
		if len(s) <= digits {
			s = strings.Repeat("0", digits-len(s)+1) + s
		}
		s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	}
	if negative {
		s = "-" + s
	}
	return s
}
func Add(left, right Value) Value {
	if left.Kind == j.Object || left.Kind == j.Array {
		left = j.Str(left.JSString())
	}
	if right.Kind == j.Object || right.Kind == j.Array {
		right = j.Str(right.JSString())
	}
	if left.Kind == j.String || right.Kind == j.String {
		return j.Str(left.JSString() + right.JSString())
	}
	return j.Num(left.JSNumber() + right.JSNumber())
}
func Round(n float64) float64 {
	if math.IsNaN(n) || math.IsInf(n, 0) || n == 0 {
		return n
	}
	floor := math.Floor(n)
	rounded := floor
	if n-floor >= .5 {
		rounded = floor + 1
	}
	if rounded == 0 && n < 0 {
		return math.Copysign(0, -1)
	}
	return rounded
}

func SafeClamp(value Value, min, max float64) float64 {
	return ClampValue(value, j.Num(min), j.Num(max)).Num
}
func ClampValue(value, min, max Value) Value {
	n := value.JSNumber()
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return min
	}
	return j.Num(math.Min(max.JSNumber(), math.Max(min.JSNumber(), n)))
}
func FiniteNumber(value Value, fallback float64) float64 {
	n := value.JSNumber()
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return fallback
	}
	return n
}
func SafeRatio(numerator, denominator Value) float64 {
	top, bottom := j.First(numerator, j.Num(0)).JSNumber(), j.First(denominator, j.Num(0)).JSNumber()
	if math.IsNaN(top) || math.IsInf(top, 0) || math.IsNaN(bottom) || math.IsInf(bottom, 0) || bottom <= 0 {
		return 0
	}
	return top / bottom
}

func Uint32(value Value) uint32 {
	n := value.JSNumber()
	if math.IsNaN(n) || math.IsInf(n, 0) || n == 0 {
		return 0
	}
	return uint32(int64(math.Mod(math.Trunc(n), 4294967296)))
}
