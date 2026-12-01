package phase

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"regexp"
	"strings"
)

var sourceFence = regexp.MustCompile("(?i)```(?:json)?[\\t\\n\\v\\f\\r \\x{00a0}\\x{1680}\\x{2000}-\\x{200a}\\x{2028}\\x{2029}\\x{202f}\\x{205f}\\x{3000}\\x{feff}]*([\\s\\S]*?)```")

// ExtractJSON follows phase source's whole/fence/first-to-last-object sequence.
// Groupchat's balanced-first-object extraction is intentionally a distinct API.
func ExtractJSON(raw string) *j.Value {
	text := text16.TrimSpace(raw)
	if text == "" {
		return nil
	}
	if v, err := j.Parse([]byte(text)); err == nil {
		return &v
	}
	if match := sourceFence.FindStringSubmatch(text); len(match) > 1 && match[1] != "" {
		if v, err := j.Parse([]byte(text16.TrimSpace(match[1]))); err == nil {
			return &v
		}
	}
	first, last := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}')
	if first >= 0 && last > first {
		if v, err := j.Parse([]byte(text[first : last+1])); err == nil {
			return &v
		}
	}
	return nil
}
