package icu

import (
	"unicode"
	"unicode/utf8"
)

type wordClass uint8

const (
	classNone wordClass = iota
	classWord
	classMark
	classConnector
	classMidLetter
	classMidNum
	classHan
	classHiragana
	classKatakana
)

type decodedRune struct {
	r     rune
	start int
	end   int
	class wordClass
}

// Words returns Unicode word-like segments, preserving original case.
func (e *Engine) Words(text string) ([]string, error) {
	words := []string{}
	if text == "" {
		return words, nil
	}
	runes := decodeRunes(text)
	n := len(runes)
	i := 0
	for i < n {
		c := runes[i].class
		switch c {
		case classHan, classHiragana, classKatakana:
			start := runes[i].start
			j := i + 1
			for j < n && (runes[j].class == c || runes[j].class == classMark) {
				j++
			}
			words = append(words, text[start:runes[j-1].end])
			i = j
		case classWord:
			start := runes[i].start
			j := i + 1
			for j < n {
				cur := runes[j]
				switch cur.class {
				case classWord, classMark, classConnector:
					j++
				case classMidLetter:
					if j+1 < n && runes[j+1].class == classWord && unicode.IsLetter(runes[j-1].r) && unicode.IsLetter(runes[j+1].r) {
						j++
						continue
					}
					goto emitWord
				case classMidNum:
					if j+1 < n && unicode.IsDigit(runes[j-1].r) && unicode.IsDigit(runes[j+1].r) {
						j++
						continue
					}
					goto emitWord
				default:
					goto emitWord
				}
			}
		emitWord:
			words = append(words, text[start:runes[j-1].end])
			i = j
		default:
			i++
		}
	}
	return words, nil
}

func decodeRunes(text string) []decodedRune {
	out := make([]decodedRune, 0, len(text))
	for i := 0; i < len(text); {
		// Preserve WTF-8 lone surrogate boundaries as non-word delimiters.
		if i+3 <= len(text) && text[i] == 0xed && text[i+1] >= 0xa0 && text[i+1] <= 0xbf && text[i+2]&0xc0 == 0x80 {
			out = append(out, decodedRune{r: utf8.RuneError, start: i, end: i + 3, class: classNone})
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		out = append(out, decodedRune{
			r:     r,
			start: i,
			end:   i + size,
			class: classifyRune(r),
		})
		i += size
	}
	return out
}

func classifyRune(r rune) wordClass {
	if r == utf8.RuneError || r == 0 {
		return classNone
	}
	switch {
	case unicode.Is(unicode.Han, r):
		return classHan
	case unicode.Is(unicode.Hiragana, r):
		return classHiragana
	case unicode.Is(unicode.Katakana, r) || r == '\u30FC':
		return classKatakana
	case unicode.IsLetter(r) || unicode.IsNumber(r):
		return classWord
	case unicode.IsMark(r):
		return classMark
	case unicode.Is(unicode.Pc, r):
		return classConnector
	case r == '\'' || r == '\u2019':
		return classMidLetter
	case r == '.' || r == ',':
		return classMidNum
	default:
		return classNone
	}
}
