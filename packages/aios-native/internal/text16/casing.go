package text16

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16/internal/ucd17"
)

//go:generate go run ./generate -out internal/ucd17

// UnicodeVersion pins casing and predicates independently of the Go toolchain.
const UnicodeVersion = ucd17.Version

func IsLetter(r rune) bool        { return ucd17.IsLetter(r) }
func IsNumber(r rune) bool        { return ucd17.IsNumber(r) }
func IsCased(r rune) bool         { return ucd17.IsCased(r) }
func IsCaseIgnorable(r rune) bool { return ucd17.IsCaseIgnorable(r) }

// IsCJKScript tests Script=Han/Hiragana/Katakana/Hangul, not Script_Extensions.
// Memory's separate literal BMP CJK regexp has a different contract.
func IsCJKScript(r rune) bool { return ucd17.IsCJKScript(r) }

// IsUnspacedScript tests exactly Script=Han/Hiragana/Katakana, excluding Hangul
// and Script_Extensions. This is the memo CLI dedup/hint contract.
func IsUnspacedScript(r rune) bool { return ucd17.IsUnspacedScript(r) }

// IsPunctuationOrSymbol tests General_Category P or S from pinned Unicode 17.
func IsPunctuationOrSymbol(r rune) bool { return ucd17.IsPunctuationOrSymbol(r) }

func pointAt(units []uint16, index int) (rune, int) {
	r := rune(units[index])
	if r >= 0xd800 && r <= 0xdbff && index+1 < len(units) && units[index+1] >= 0xdc00 && units[index+1] <= 0xdfff {
		return utf16.DecodeRune(r, rune(units[index+1])), 2
	}
	return r, 1
}

// RootLower implements Unicode 17 default full lowercase on original UTF-16
// input. Isolated surrogates survive and break casing context, as in JavaScript.
// It needs neither ICU initialization nor a production Node process.
// Bytes outside the package's UTF-8/WTF-8 representation stay intact so a later
// JSON boundary rejects them; casing must not silently repair invalid encoding.
func RootLower(text string) string {
	ascii := true
	for i := 0; i < len(text); i++ {
		if text[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return strings.ToLower(text)
	}
	for remaining := text; remaining != ""; {
		r, size := next(remaining)
		if r == utf8.RuneError && size == 1 {
			return text
		}
		remaining = remaining[size:]
	}
	units := Units(text)
	out := make([]uint16, 0, len(units))
	previousCased := false
	for i := 0; i < len(units); {
		r, width := pointAt(units, i)
		final := false
		if r == ucd17.FinalSigma && previousCased {
			// Case_Ignorable has priority over Cased: U+0345 belongs to both.
			// Inspect original following characters, never mapped output.
			nextCased := false
			for j := i + width; j < len(units); {
				next, size := pointAt(units, j)
				if !IsCaseIgnorable(next) {
					nextCased = IsCased(next)
					break
				}
				j += size
			}
			final = !nextCased
		}
		if final {
			out = append(out, uint16(ucd17.FinalSigmaLower))
		} else if mapped, ok := ucd17.LowerMapping(r); ok {
			out = append(out, Units(mapped)...)
		} else {
			out = append(out, units[i:i+width]...)
		}
		if !IsCaseIgnorable(r) {
			previousCased = IsCased(r)
		}
		i += width
	}
	return FromUnits(out)
}

// RootUpper implements Unicode 17 default full uppercase on original UTF-16.
// Root uppercase has no conditional rule that changes its mapping; the pinned
// generator verifies that fact and rejects unsupported new root conditions.
// Isolated surrogates and malformed internal bytes follow RootLower's policy.
func RootUpper(text string) string {
	ascii := true
	for i := 0; i < len(text); i++ {
		if text[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return strings.ToUpper(text)
	}
	for remaining := text; remaining != ""; {
		r, size := next(remaining)
		if r == utf8.RuneError && size == 1 {
			return text
		}
		remaining = remaining[size:]
	}
	units := Units(text)
	out := make([]uint16, 0, len(units))
	for i := 0; i < len(units); {
		r, width := pointAt(units, i)
		if mapped, ok := ucd17.UpperMapping(r); ok {
			out = append(out, Units(mapped)...)
		} else {
			out = append(out, units[i:i+width]...)
		}
		i += width
	}
	return FromUnits(out)
}
