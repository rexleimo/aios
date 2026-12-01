package credentials

import (
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Strip is Python 3.12 str.strip, measured against the frozen public oracle.
// In particular U+001C..001F and U+0085 are included; U+FEFF is not. It is not
// the JavaScript whitespace policy used by JSON-RPC framing/numeric coercion.
func Strip(text string) string {
	return strings.TrimFunc(text, func(r rune) bool {
		return r >= 9 && r <= 13 || r >= 0x1c && r <= 0x20 || r == 0x85 ||
			r == 0xa0 || r == 0x1680 || r >= 0x2000 && r <= 0x200a ||
			r == 0x2028 || r == 0x2029 || r == 0x202f || r == 0x205f || r == 0x3000
	})
}

// CLIText retains the old Node helper's additional stdout.trim on get only.
func CLIText(text string) string {
	return text16.TrimSpace(text)
}
