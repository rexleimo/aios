package scalar

import "github.com/rexleimo/aios/packages/aios-native/internal/text16"

// ReplaceFirstLiteral preserves String.replace's UTF-16 literal search and its
// replacement-string dollar substitutions; no regular-expression engine is used.
func ReplaceFirstLiteral(source, search, replacement string) (string, bool) {
	input, needle, replace := text16.Units(source), text16.Units(search), text16.Units(replacement)
	position := -1
	for i := 0; i+len(needle) <= len(input); i++ {
		match := true
		for k, u := range needle {
			if input[i+k] != u {
				match = false
				break
			}
		}
		if match {
			position = i
			break
		}
	}
	if position < 0 {
		return source, false
	}
	out := append([]uint16{}, input[:position]...)
	for i := 0; i < len(replace); i++ {
		u := replace[i]
		if u == '$' && i+1 < len(replace) {
			next := replace[i+1]
			switch next {
			case '$':
				out = append(out, '$')
				i++
				continue
			case '&':
				out = append(out, needle...)
				i++
				continue
			case '`':
				out = append(out, input[:position]...)
				i++
				continue
			case '\'':
				out = append(out, input[position+len(needle):]...)
				i++
				continue
			}
		}
		out = append(out, u)
	}
	out = append(out, input[position+len(needle):]...)
	return text16.FromUnits(out), true
}
