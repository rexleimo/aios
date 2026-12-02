package projection

import (
	"strings"
	"unicode"
)

// ActionTokens mirrors the source CLI fragment lexer. Tokens are data and are
// never passed to a shell. Semantic command owners decide supported operations.
func ActionTokens(raw string) []string {
	raw = strings.TrimSpace(raw)
	found := false
	for _, prefix := range []string{"aios ", "~/.aios/bin/aios ", "node scripts/aios.mjs "} {
		if strings.HasPrefix(raw, prefix) {
			raw = strings.TrimPrefix(raw, prefix)
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	tokens := []string{}
	token := []rune{}
	var quote rune
	escaping := false
	for _, r := range raw {
		if escaping {
			token = append(token, r)
			escaping = false
			continue
		}
		if r == '\\' && quote != 0 {
			escaping = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				token = append(token, r)
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if unicode.IsSpace(r) {
			if len(token) > 0 {
				tokens = append(tokens, string(token))
				token = nil
			}
			continue
		}
		token = append(token, r)
	}
	if len(token) > 0 {
		tokens = append(tokens, string(token))
	}
	return tokens
}
