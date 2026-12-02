package memory

import (
	"encoding/json"
	"unicode/utf16"
)

type wireText []uint16

func (value wireText) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(utf16.Decode(value)))
}

func (value wireText) appendString(text string) wireText {
	return append(value, utf16.Encode([]rune(text))...)
}

func clippedText(value string, limit int) wireText {
	return clippedUnits(utf16.Encode([]rune(value)), limit)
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
	cut := limit - 1
	if cut > 0 && units[cut-1] >= 0xD800 && units[cut-1] <= 0xDBFF {
		cut--
	}
	return append(units[:cut:cut], uint16('…'))
}

func messageWithClip(prefix, value string, limit int, suffix string) wireText {
	text := wireText(nil).appendString(prefix)
	text = append(text, clippedText(value, limit)...)
	return text.appendString(suffix)
}
