package value

import (
	"strings"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
)

type Language struct{ u *icu.Engine }

func NewLanguage(directory string) (*Language, error) {
	u, err := icu.NewWithDirectory(directory)
	if err != nil {
		return nil, err
	}
	return &Language{u}, nil
}
func (l *Language) Close()                  { l.u.Close() }
func (l *Language) Err() error              { return l.u.Err() }
func (l *Language) Lower(s string) string   { return l.u.Lower(s) }
func (l *Language) Compare(a, b string) int { return l.u.Compare(a, b) }
func (l *Language) Tokens(text string) []string {
	chunks := strings.FieldsFunc(l.Lower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	tokens := []string{}
	for _, chunk := range chunks {
		chars := []rune{}
		for _, r := range chunk {
			if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
				chars = append(chars, r)
			}
		}
		if len(chars) > 0 {
			if len(chars) == 1 {
				tokens = append(tokens, string(chars[0]))
				continue
			}
			for i := 0; i < len(chars)-1; i++ {
				tokens = append(tokens, string(chars[i:i+2]))
			}
			if len(Units(chunk)) <= 8 {
				tokens = append(tokens, chunk)
			}
			continue
		}
		if len(Units(chunk)) >= 2 {
			tokens = append(tokens, chunk)
		}
	}
	return Unique(tokens)
}
func (l *Language) Score(tokens []string, text string) float64 {
	if len(tokens) == 0 {
		return 0
	}
	other := l.Tokens(text)
	seen := map[string]bool{}
	for _, t := range other {
		seen[t] = true
	}
	hits := 0
	for _, t := range tokens {
		if seen[t] {
			hits++
		}
		seen[t] = true
	}
	return float64(hits)/float64(max(1, len(seen)))*0.6 + float64(hits)/float64(len(tokens))*0.4
}
