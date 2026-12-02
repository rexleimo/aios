package phase

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"regexp"
	"strings"
)

var sourceFence = regexp.MustCompile("(?i)```(?:json)?\\s*([\\s\\S]*?)```")

// ExtractJSON follows phase source's whole/fence/first-to-last-object sequence.
// Groupchat's balanced-first-object extraction is intentionally a distinct API.
func ExtractJSON(raw string) *p.Value {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil
	}
	if v, err := p.Parse([]byte(text)); err == nil {
		return &v
	}
	if match := sourceFence.FindStringSubmatch(text); len(match) > 1 && match[1] != "" {
		if v, err := p.Parse([]byte(strings.TrimSpace(match[1]))); err == nil {
			return &v
		}
	}
	first, last := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}')
	if first >= 0 && last > first {
		if v, err := p.Parse([]byte(text[first : last+1])); err == nil {
			return &v
		}
	}
	return nil
}
