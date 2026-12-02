package skills

import (
	"regexp"
	"strconv"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func NormalizeEOL(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}
func unquote(text string) string {
	text = strings.TrimSpace(text)
	if len(text) >= 2 && (text[0] == '"' && text[len(text)-1] == '"' || text[0] == '\'' && text[len(text)-1] == '\'') {
		return text[1 : len(text)-1]
	}
	return text
}
func frontValue(text string) *v.Value {
	text = strings.TrimSpace(text)
	switch text {
	case "null", "~":
		return &v.Value{Kind: v.Null}
	case "true":
		return v.NewBool(true)
	case "false":
		return v.NewBool(false)
	}
	if regexp.MustCompile(`^-?\d+(\.\d+)?$`).MatchString(text) {
		n, _ := strconv.ParseFloat(text, 64)
		return v.NewNumber(n)
	}
	if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") {
		result := v.NewArray()
		inner := strings.TrimSpace(text[1 : len(text)-1])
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
		inner := strings.TrimSpace(text[1 : len(text)-1])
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
				result.Set(strings.TrimSpace(key), frontValue(value))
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
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			index++
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			index++
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if value == "" || value == "|" || value == ">" {
			nested := v.NewObject()
			index++
			for index < close {
				line = lines[index]
				if !strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "\t") && strings.TrimSpace(line) != "" {
					break
				}
				if nkey, nvalue, ok := strings.Cut(strings.TrimSpace(line), ":"); ok {
					nvalue = strings.TrimSpace(nvalue)
					if nvalue == "" {
						nvalue = "null"
					}
					nested.Set(strings.TrimSpace(nkey), frontValue(nvalue))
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
		if hasColon && internal[strings.TrimSpace(key)] {
			index++
			for index < close {
				next := lines[index]
				if next != "" && (strings.HasPrefix(next, "  ") || strings.HasPrefix(next, "\t") || strings.TrimSpace(next) == "") {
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
