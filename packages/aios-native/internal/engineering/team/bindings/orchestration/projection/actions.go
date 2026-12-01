package projection

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
	"unicode"
)

// ActionTokens mirrors the source CLI fragment lexer. Tokens are data and are
// never passed to a shell. Semantic command owners decide supported operations.
func ActionTokens(raw string) []string {
	raw = text16.TrimSpace(raw)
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
	token := []uint16{}
	var quote uint16
	escaping := false
	for _, unit := range text16.Units(raw) {
		if escaping {
			token = append(token, unit)
			escaping = false
			continue
		}
		if unit == '\\' && quote != 0 {
			escaping = true
			continue
		}
		if quote != 0 {
			if unit == quote {
				quote = 0
			} else {
				token = append(token, unit)
			}
			continue
		}
		if unit == '\'' || unit == '"' {
			quote = unit
			continue
		}
		if unit == 0xfeff || unit != 0x85 && unicode.IsSpace(rune(unit)) {
			if len(token) > 0 {
				tokens = append(tokens, text16.FromUnits(token))
				token = nil
			}
			continue
		}
		token = append(token, unit)
	}
	if len(token) > 0 {
		tokens = append(tokens, text16.FromUnits(token))
	}
	return tokens
}
