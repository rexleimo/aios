package yaml

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var unknownAnchor = regexp.MustCompile(`unknown anchor '([^']+)' referenced`)
var parserLine = regexp.MustCompile(`line (\d+): (.*)`)

func pretty(raw, message string, line, column int) string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if line < 1 {
		line = 1
	}
	if column < 1 {
		column = 1
	}
	var context string
	if line > 1 && line-2 < len(lines) {
		context = lines[line-2] + "\n"
	}
	current := ""
	if line-1 < len(lines) {
		current = lines[line-1]
	}
	runes := []rune(current)
	prefixEnd := column - 1
	if prefixEnd > len(runes) {
		prefixEnd = len(runes)
	}
	units := len(text16.Units(string(runes[:prefixEnd])))
	context += current + "\n" + strings.Repeat(" ", units) + "^\n"
	return fmt.Sprintf("%s at line %d, column %d:\n\n%s", message, line, units+1, context)
}
func parserFailure(raw string, err error) error {
	if matched := unknownAnchor.FindStringSubmatch(err.Error()); len(matched) > 1 {
		return &values.Fault{Name: "ReferenceError", Message: "Unresolved alias (the anchor must be set before the alias): " + matched[1]}
	}
	matched := parserLine.FindStringSubmatch(err.Error())
	if len(matched) > 2 {
		line, _ := strconv.Atoi(matched[1])
		message := matched[2]
		// Unterminated flow collections are located at their actual EOF line.
		if strings.Contains(message, "did not find expected node content") || strings.Contains(message, "did not find expected ',' or ']'") {
			if strings.Contains(raw, "[") && !strings.Contains(raw, "]") {
				line = len(strings.Split(raw, "\n"))
				return fmt.Errorf("yaml-parse-failed: %s", pretty(raw, "Flow sequence in block collection must be sufficiently indented and end with a ]", line, 1))
			}
		}
		return fmt.Errorf("yaml-parse-failed: %s", pretty(raw, message, line, 1))
	}
	return fmt.Errorf("yaml-parse-failed: %s", strings.TrimPrefix(err.Error(), "yaml: "))
}
