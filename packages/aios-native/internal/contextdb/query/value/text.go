package value

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Text keeps JS UTF-16 slice boundaries intact through records and JSON.
type Text []uint16

func Units(v any) Text {
	if t, ok := v.(Text); ok {
		return t
	}
	if Nullish(v) {
		return Text{}
	}
	return text16.Units(String(v))
}
func (t Text) String() string { return text16.FromUnits(t) }
func White(r rune) bool       { return text16.IsSpace(r) }
func (t Text) Trim() Text {
	for len(t) > 0 && White(rune(t[0])) {
		t = t[1:]
	}
	return t.TrimEnd()
}
func (t Text) TrimEnd() Text {
	for len(t) > 0 && White(rune(t[len(t)-1])) {
		t = t[:len(t)-1]
	}
	return t
}
func TrimString(s string) string { return Units(s).Trim().String() }
func Inline(v any) Text {
	t := Units(v)
	out := Text{}
	space := false
	for _, u := range t {
		if White(rune(u)) {
			space = len(out) > 0
			continue
		}
		if space {
			out = append(out, ' ')
			space = false
		}
		out = append(out, u)
	}
	return out
}
func (t Text) Slice(start, end int) Text {
	n := len(t)
	if start < 0 {
		start = n + start
	}
	if end < 0 {
		end = n + end
	}
	start = max(0, min(start, n))
	end = max(start, min(end, n))
	return t[start:end]
}
func Concat(parts ...any) Text {
	out := Text{}
	for _, p := range parts {
		out = append(out, Units(p)...)
	}
	return out
}
func Lines(lines []Text) Text {
	out := Text{}
	for i, line := range lines {
		if i > 0 {
			out = append(out, '\n')
		}
		out = append(out, line...)
	}
	return out
}
func UnitCompare(a, b string) int {
	x, y := Units(a), Units(b)
	for i := 0; i < min(len(x), len(y)); i++ {
		if x[i] < y[i] {
			return -1
		}
		if x[i] > y[i] {
			return 1
		}
	}
	if len(x) < len(y) {
		return -1
	}
	if len(x) > len(y) {
		return 1
	}
	return 0
}
func (t Text) MarshalJSON() ([]byte, error) {
	return text16.Quote(t.String())
}
