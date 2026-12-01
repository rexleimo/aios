package value

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// JSONError keeps the public metadata-warning grammar compatible with V8.
// JSONL scans intentionally use their separate, content-free skip warning.
func JSONError(raw []byte, err error) string {
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) {
		return err.Error()
	}
	message := err.Error()
	offset := max(0, min(int(syntax.Offset)-1, len(raw)))
	atEOF := false
	eofContext := ""
	if int(syntax.Offset) == len(raw) {
		// Go's scanner may report its synthetic EOF space at the last byte's
		// offset. Probe the same parser to distinguish EOF from a real token.
		var ignored any
		var probeSyntax *json.SyntaxError
		probe := append(append([]byte(nil), raw...), '#')
		if errors.As(json.Unmarshal(probe, &ignored), &probeSyntax) && int(probeSyntax.Offset) > len(raw) {
			atEOF = true
			offset = len(raw)
			eofContext = probeSyntax.Error()
		}
	}
	unterminatedString := false
	if message == "unexpected end of JSON input" {
		offset = len(raw)
		// Let the existing parser identify an unfinished token. A newline
		// distinguishes an open string from an unfinished container without
		// interpreting quoted numeric-looking text as a number.
		probe := append(append([]byte(nil), raw...), '\n')
		var ignored any
		if probeErr := json.Unmarshal(probe, &ignored); probeErr != nil {
			context := probeErr.Error()
			unterminatedString = strings.Contains(context, "in string literal")
			if numericJSONError(context) != "" {
				message = context
			}
		}
		if !unterminatedString && (strings.Contains(eofContext, "after object key") ||
			strings.Contains(eofContext, "after array element") || strings.Contains(eofContext, "looking for beginning of object key string")) {
			message = eofContext
		}
	}
	position := len(Units(string(raw[:offset])))
	line, column := 1, 1
	previousCR := false
	for _, unit := range Units(string(raw[:offset])) {
		switch unit {
		case '\r':
			line++
			column = 1
		case '\n':
			if !previousCR {
				line++
			}
			column = 1
		default:
			column++
		}
		previousCR = unit == '\r'
	}
	atPosition := func(label string) string {
		return fmt.Sprintf("%s at position %d (line %d column %d)", label, position, line, column)
	}
	at := func(label string) string { return atPosition(label + " in JSON") }
	if label := numericJSONError(message); label != "" {
		return at(label)
	}
	if offset > 0 && offset < len(raw) && raw[offset-1] == '0' && raw[offset] >= '0' && raw[offset] <= '9' &&
		(strings.Contains(message, "after object key:value pair") || strings.Contains(message, "after array element") || strings.Contains(message, "after top-level value")) {
		return at("Unexpected number")
	}
	switch {
	case unterminatedString:
		return at("Unterminated string")
	case message == "unexpected end of JSON input":
		return "Unexpected end of JSON input"
	case atEOF && (strings.Contains(message, "in literal ") || strings.Contains(message, "in string escape code")):
		return "Unexpected end of JSON input"
	case strings.Contains(message, "looking for beginning of object key string"):
		label := "Expected double-quoted property name"
		if strings.HasSuffix(Units(string(raw[:offset])).TrimEnd().String(), "{") {
			label = "Expected property name or '}'"
		}
		return at(label)
	case strings.Contains(message, "after object key:value pair"):
		return at("Expected ',' or '}' after property value")
	case strings.Contains(message, "after object key"):
		return at("Expected ':' after property name")
	case strings.Contains(message, "after array element"):
		return at("Expected ',' or ']' after array element")
	case strings.Contains(message, "after top-level value"):
		return atPosition("Unexpected non-whitespace character after JSON")
	case strings.Contains(message, "in string escape code"):
		return at("Bad escaped character")
	case strings.Contains(message, "in \\u hexadecimal character escape"):
		return at("Bad Unicode escape")
	case strings.Contains(message, "in string literal"):
		return at("Bad control character in string literal")
	}
	if offset < len(raw) {
		text := Units(string(raw))
		token := Units(string(raw[offset:]))
		if len(text) <= 20 {
			return fmt.Sprintf("Unexpected token '%s', \"%s\" is not valid JSON", token.Slice(0, 1).String(), text.String())
		}
		start := max(0, position-10)
		end := min(len(text), position+10)
		before, after := "", ""
		if start > 0 {
			before = "..."
		}
		if end < len(text) {
			after = "..."
		}
		return fmt.Sprintf("Unexpected token '%s', %s\"%s\"%s is not valid JSON", token.Slice(0, 1).String(), before, text.Slice(start, end).String(), after)
	}
	return message
}

func numericJSONError(message string) string {
	switch {
	case strings.Contains(message, "after decimal point in numeric literal"):
		return "Unterminated fractional number"
	case strings.Contains(message, "in exponent of numeric literal"):
		return "Exponent part is missing a number"
	case strings.Contains(message, "in numeric literal"):
		return "No number after minus sign"
	}
	return ""
}
