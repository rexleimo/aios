package compatibility

import "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility/scalar"

func Fixed(value float64, digits int) string             { return scalar.Fixed(value, digits) }
func Add(left, right Value) Value                        { return scalar.Add(left, right) }
func Round(value float64) float64                        { return scalar.Round(value) }
func SafeClamp(value Value, min, max float64) float64    { return scalar.SafeClamp(value, min, max) }
func ClampValue(value, min, max Value) Value             { return scalar.ClampValue(value, min, max) }
func FiniteNumber(value Value, fallback float64) float64 { return scalar.FiniteNumber(value, fallback) }
func SafeRatio(numerator, denominator Value) float64     { return scalar.SafeRatio(numerator, denominator) }
func Uint32(value Value) uint32                          { return scalar.Uint32(value) }
func StringCharacters(value string) []Value              { return scalar.StringCharacters(value) }
func ReplaceFirstLiteral(source, search, replacement string) (string, bool) {
	return scalar.ReplaceFirstLiteral(source, search, replacement)
}
