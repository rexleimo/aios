// Package json ports the existing JSON text-surgery grammar. Offsets are bytes
// internally; only observable scanner diagnostics count source UTF-16 units.
package json

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Member struct {
	Key                            string
	KeyStart, ValueStart, ValueEnd int
}

func skipString(text string, start int) (int, error) {
	for i := start + 1; i < len(text); i++ {
		if text[i] == '\\' {
			i++
			continue
		}
		if text[i] == '"' {
			return i + 1, nil
		}
	}
	return 0, fmt.Errorf("unterminated JSON string")
}
func ScanValueEnd(text string, start int) (int, error) {
	if start >= len(text) {
		return 0, fmt.Errorf("empty JSON value")
	}
	first := text[start]
	if first == '"' || first == '\'' {
		return skipString(text, start)
	}
	if first == '{' || first == '[' {
		closer := byte('}')
		if first == '[' {
			closer = ']'
		}
		depth := 0
		for i := start; i < len(text); i++ {
			if text[i] == '"' {
				after, err := skipString(text, i)
				if err != nil {
					return 0, err
				}
				i = after - 1
				continue
			}
			if text[i] == '{' || text[i] == '[' {
				depth++
			} else if text[i] == '}' || text[i] == ']' {
				depth--
				if depth == 0 {
					if text[i] != closer {
						return 0, fmt.Errorf("JSON bracket mismatch at %d", len(text16.Units(text[:i])))
					}
					return i + 1, nil
				}
			}
		}
		return 0, fmt.Errorf("unbalanced JSON brackets")
	}
	i := start
	for i < len(text) && !strings.ContainsRune(",}]", rune(text[i])) {
		i++
	}
	return i, nil
}
func spaceAt(text string, at int) int {
	for at < len(text) {
		r, size := utf8.DecodeRuneInString(text[at:])
		if !text16.IsSpace(r) {
			break
		}
		at += size
	}
	return at
}
func ScanObjectMembers(text string, start int) ([]Member, error) {
	if start < 0 || start >= len(text) || text[start] != '{' {
		return nil, fmt.Errorf("expected object start")
	}
	result := []Member{}
	at := start + 1
	for at < len(text) {
		for {
			at = spaceAt(text, at)
			if at < len(text) && text[at] == ',' {
				at++
				continue
			}
			break
		}
		if at < len(text) && text[at] == '}' {
			return result, nil
		}
		if at >= len(text) || text[at] != '"' {
			return nil, fmt.Errorf("expected JSON key at %d", len(text16.Units(text[:at])))
		}
		keyStart := at
		afterKey, err := skipString(text, at)
		if err != nil {
			return nil, err
		}
		colon := strings.IndexByte(text[afterKey:], ':')
		if colon < 0 {
			return nil, fmt.Errorf("missing JSON colon")
		}
		colon += afterKey
		valueStart := spaceAt(text, colon+1)
		valueEnd, err := ScanValueEnd(text, valueStart)
		if err != nil {
			return nil, err
		}
		var key string
		if err := text16.Unmarshal([]byte(text[keyStart:afterKey]), &key); err != nil {
			return nil, err
		}
		result = append(result, Member{key, keyStart, valueStart, valueEnd})
		at = valueEnd
	}
	return nil, fmt.Errorf("unterminated JSON object")
}
func FindBucketStart(text string, path []string) int {
	cursor := strings.IndexByte(text, '{')
	if cursor < 0 {
		return -1
	}
	for _, segment := range path {
		members, err := ScanObjectMembers(text, cursor)
		if err != nil {
			return -1
		}
		found := false
		for _, member := range members {
			if member.Key == segment {
				if member.ValueStart >= len(text) || text[member.ValueStart] != '{' {
					return -1
				}
				cursor = member.ValueStart
				found = true
				break
			}
		}
		if !found {
			return -1
		}
	}
	return cursor
}
