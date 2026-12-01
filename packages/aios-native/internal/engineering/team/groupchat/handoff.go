package groupchat

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"regexp"
	"strings"
)

const ecmaSpace = `[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

var jsonFence = regexp.MustCompile("(?i)```(?:json)?" + ecmaSpace + "*\\n?([\\s\\S]*?)\\n?```")

// ExtractHandoff is the shared public extraction operation used by SDK adapters.
func ExtractHandoff(raw string) *j.Value { return extractHandoff(raw) }

// 中文注释：只取第一个 fence 内首个平衡对象，字符串内括号和转义不计深度。
// 首对象损坏时保持 source 的 null，不搜索后续对象伪造成功。
func extractHandoff(raw string) *j.Value {
	candidate := text16.TrimSpace(raw)
	if match := jsonFence.FindStringSubmatch(candidate); match != nil {
		candidate = text16.TrimSpace(match[1])
	}
	start := strings.IndexByte(candidate, '{')
	if start < 0 {
		return nil
	}
	depth := 0
	inString, escaped := false, false
	for n := start; n < len(candidate); n++ {
		ch := candidate[n]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inString {
			escaped = true
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if ch == '{' {
			depth++
		}
		if ch == '}' {
			depth--
			if depth == 0 {
				value, err := j.Parse([]byte(candidate[start : n+1]))
				if err == nil {
					return &value
				}
				return nil
			}
		}
	}
	return nil
}
