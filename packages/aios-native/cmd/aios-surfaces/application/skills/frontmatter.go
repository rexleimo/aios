package skills

import (
	"regexp"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func NormalizeEOL(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}
func unquote(text string) string {
	text = text16.TrimSpace(text)
	if len(text) >= 2 && (text[0] == '"' && text[len(text)-1] == '"' || text[0] == '\'' && text[len(text)-1] == '\'') {
		return text[1 : len(text)-1]
	}
	return text
}
func frontValue(text string) *v.Value {
	text = text16.TrimSpace(text)
	switch text {
	case "null", "~":
		return &v.Value{Kind: v.Null}
	case "true":
		return v.NewBool(true)
	case "false":
		return v.NewBool(false)
	}
	if regexp.MustCompile(`^-?\d+(\.\d+)?$`).MatchString(text) {
		return v.NewNumber(text16.ParseNumber(text))
	}
	if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") {
		result := v.NewArray()
		inner := text16.TrimSpace(text[1 : len(text)-1])
		if inner != "" {
			for _, item := range strings.Split(inner, ",") {
				if value := unquote(item); value != "" {
					result.Items = append(result.Items, v.NewString(value))
				}
			}
		}
		return result
	}
	if strings.HasPrefix(text, "{") && strings.HasSuffix(text, "}") {
		result := v.NewObject()
		inner := text16.TrimSpace(text[1 : len(text)-1])
		parts := []string{}
		depth, start := 0, 0
		for index, char := range inner {
			switch char {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			case ',':
				if depth == 0 {
					parts = append(parts, inner[start:index])
					start = index + 1
				}
			}
		}
		if start < len(inner) {
			parts = append(parts, inner[start:])
		}
		for _, part := range parts {
			key, value, ok := strings.Cut(part, ":")
			if ok {
				result.Set(text16.TrimSpace(key), frontValue(value))
			}
		}
		return result
	}
	return v.NewString(unquote(text))
}
func frontLines(text string) ([]string, int) {
	lines := strings.Split(NormalizeEOL(text), "\n")
	if lines[0] != "---" {
		return lines, -1
	}
	for index := 1; index < len(lines); index++ {
		if lines[index] == "---" {
			return lines, index
		}
	}
	return lines, -1
}
func ParseFrontmatter(text string) *v.Value {
	lines, close := frontLines(text)
	result := v.NewObject()
	if close < 0 {
		return result
	}
	for index := 1; index < close; {
		line := lines[index]
		trimmed := text16.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			index++
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			index++
			continue
		}
		key, value = text16.TrimSpace(key), text16.TrimSpace(value)
		if value == "" || value == "|" || value == ">" {
			nested := v.NewObject()
			index++
			for index < close {
				line = lines[index]
				if !strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "\t") && text16.TrimSpace(line) != "" {
					break
				}
				if nkey, nvalue, ok := strings.Cut(text16.TrimSpace(line), ":"); ok {
					nvalue = text16.TrimSpace(nvalue)
					if nvalue == "" {
						nvalue = "null"
					}
					nested.Set(text16.TrimSpace(nkey), frontValue(nvalue))
				}
				index++
			}
			result.Set(key, nested)
		} else {
			result.Set(key, frontValue(value))
			index++
		}
	}
	return result
}
func StripFrontmatter(text string) string {
	text = NormalizeEOL(text)
	lines, close := frontLines(text)
	if close < 0 {
		return text
	}
	internal := map[string]bool{"installCatalogName": true, "clients": true, "scopes": true, "defaultInstall": true, "tags": true, "repoTargets": true, "targetRelativePathBySurface": true}
	top := []string{}
	for index := 1; index < close; {
		line := lines[index]
		key, _, hasColon := strings.Cut(line, ":")
		if hasColon && internal[text16.TrimSpace(key)] {
			index++
			for index < close {
				next := lines[index]
				if next != "" && (strings.HasPrefix(next, "  ") || strings.HasPrefix(next, "\t") || text16.TrimSpace(next) == "") {
					index++
					continue
				}
				break
			}
			continue
		}
		top = append(top, line)
		index++
	}
	for len(top) > 1 && top[len(top)-1] == "" {
		top = top[:len(top)-1]
	}
	return strings.Join(append(append([]string{"---"}, top...), lines[close:]...), "\n")
}
