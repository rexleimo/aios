// Package text16 preserves JavaScript UTF-16 strings at JSON and text boundaries.
// Go strings use UTF-8 with WTF-8 encodings for isolated surrogate code units.
// Call UTF8 explicitly when writing plain text; JSON must use this package.
package text16

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// IsSpace matches ECMAScript WhiteSpace and LineTerminator (also /\s/u).
// U+0085 is excluded; U+FEFF is included independently of Go's Unicode tables.
func IsSpace(r rune) bool {
	return r == ' ' || r >= '\t' && r <= '\r' || r == '\u00a0' || r == '\u1680' ||
		r >= '\u2000' && r <= '\u200a' || r == '\u2028' || r == '\u2029' ||
		r == '\u202f' || r == '\u205f' || r == '\u3000' || r == '\ufeff'
}

// RegexpSpace derives its BMP character class from the same pinned predicate.
// Callers can express source protocol regexps without copying Unicode tables.
var RegexpSpace = func() string {
	var out strings.Builder
	out.WriteByte('[')
	for r := rune(0); r <= 0xffff; r++ {
		if IsSpace(r) {
			fmt.Fprintf(&out, `\x{%x}`, r)
		}
	}
	out.WriteByte(']')
	return out.String()
}()

func Slice(text string, start, end int) string {
	units := Units(text)
	if start < 0 {
		start += len(units)
	}
	if end < 0 {
		end += len(units)
	}
	start = min(len(units), max(0, start))
	end = min(len(units), max(start, end))
	return FromUnits(units[start:end])
}

// TrimSpace trims exactly ECMAScript whitespace without changing retained units.
func TrimSpace(text string) string { return strings.TrimFunc(text, IsSpace) }

func next(text string) (rune, int) {
	if len(text) >= 3 && text[0] == 0xed && text[1] >= 0xa0 && text[1] <= 0xbf && text[2]&0xc0 == 0x80 {
		return rune(text[0]&15)<<12 | rune(text[1]&63)<<6 | rune(text[2]&63), 3
	}
	return utf8.DecodeRuneInString(text)
}

// Units returns exact UTF-16 units, including isolated surrogates.
func Units(text string) []uint16 {
	units := make([]uint16, 0, len(text))
	for len(text) > 0 {
		r, size := next(text)
		if r > 0xffff {
			hi, lo := utf16.EncodeRune(r)
			units = append(units, uint16(hi), uint16(lo))
		} else {
			units = append(units, uint16(r))
		}
		text = text[size:]
	}
	return units
}

// FromUnits combines valid pairs and retains every isolated unit as WTF-8.
func FromUnits(units []uint16) string {
	var out strings.Builder
	for i := 0; i < len(units); i++ {
		u := units[i]
		if u >= 0xd800 && u <= 0xdbff && i+1 < len(units) && units[i+1] >= 0xdc00 && units[i+1] <= 0xdfff {
			out.WriteRune(utf16.DecodeRune(rune(u), rune(units[i+1])))
			i++
		} else if u >= 0xd800 && u <= 0xdfff {
			out.Write([]byte{0xe0 | byte(u>>12), 0x80 | byte(u>>6&63), 0x80 | byte(u&63)})
		} else {
			out.WriteRune(rune(u))
		}
	}
	return out.String()
}

// UTF8 matches Node's Buffer/string file encoding: each isolated surrogate
// becomes one U+FFFD. It is deliberately separate from lossless JSON encoding.
func UTF8(text string) string { return string(utf16.Decode(Units(text))) }

// Quote produces a JSON string without normalizing isolated UTF-16 units.
func Quote(text string) ([]byte, error) {
	out := []byte{'"'}
	const hex = "0123456789abcdef"
	for len(text) > 0 {
		r, size := next(text)
		if r == utf8.RuneError && size == 1 {
			return nil, fmt.Errorf("text16: invalid UTF-8 outside WTF-8 surrogate encoding")
		}
		switch r {
		case '"', '\\':
			out = append(out, '\\', byte(r))
		case '\n':
			out = append(out, '\\', 'n')
		case '\r':
			out = append(out, '\\', 'r')
		case '\t':
			out = append(out, '\\', 't')
		case '\b':
			out = append(out, '\\', 'b')
		case '\f':
			out = append(out, '\\', 'f')
		default:
			if r < 0x20 || utf16.IsSurrogate(r) {
				out = append(out, '\\', 'u', hex[r>>12], hex[r>>8&15], hex[r>>4&15], hex[r&15])
			} else {
				out = append(out, text[:size]...)
			}
		}
		text = text[size:]
	}
	return append(out, '"'), nil
}

// String preserves units when embedded in an ordinary encoding/json response.
type String string

func (text String) MarshalJSON() ([]byte, error) { return Quote(string(text)) }
