package memory

import "github.com/rexleimo/aios/packages/aios-native/internal/text16"

// A JS slice can end inside a surrogate pair. Preserve that UTF-16 code unit at
// the JSON boundary instead of silently changing the existing tool response.
type wireText []uint16

func (value wireText) MarshalJSON() ([]byte, error) {
	return text16.Quote(text16.FromUnits(value))
}

func (value wireText) appendString(text string) wireText {
	return append(value, text16.Units(text)...)
}

func clippedText(value string, limit int) wireText {
	return clippedUnits(text16.Units(value), limit)
}

func clippedUnits(value []uint16, limit int) wireText {
	start, end := 0, len(value)
	for start < end && isJSSpace(rune(value[start])) {
		start++
	}
	for end > start && isJSSpace(rune(value[end-1])) {
		end--
	}
	units := wireText(value[start:end])
	if len(units) <= limit {
		return units
	}
	return append(units[:limit-1:limit-1], uint16('…'))
}

func messageWithClip(prefix, value string, limit int, suffix string) wireText {
	text := wireText(nil).appendString(prefix)
	text = append(text, clippedText(value, limit)...)
	return text.appendString(suffix)
}
