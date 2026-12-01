package scalar

import "github.com/rexleimo/aios/packages/aios-native/internal/text16"
import j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"

// StringCharacters follows string iteration: paired surrogate units form one
// character; isolated units retain their canonical text16 representation.
func StringCharacters(text string) []Value {
	units := text16.Units(text)
	out := []Value{}
	for index := 0; index < len(units); index++ {
		end := index + 1
		if units[index] >= 0xd800 && units[index] <= 0xdbff && end < len(units) && units[end] >= 0xdc00 && units[end] <= 0xdfff {
			end++
		}
		out = append(out, j.Str(text16.FromUnits(units[index:end])))
		index = end - 1
	}
	return out
}
