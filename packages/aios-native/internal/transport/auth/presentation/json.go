// Package presentation owns Auth's bounded Python JSON text presentation, not
// JSON-RPC framing/parsing or a general Python serializer.
package presentation

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Field struct {
	Name  string
	Value any
}

type Object []Field

func quote(text string, ascii bool) string {
	encoded, err := text16.Quote(text)
	if err != nil {
		// Auth constructs strings from validated JSON/OS UTF-8. Invalid strings
		// must not turn a diagnostic into an accidental secret-bearing error.
		return `""`
	}
	if !ascii {
		return string(encoded)
	}
	var out strings.Builder
	for _, r := range string(encoded) {
		if r < 0x7f {
			out.WriteRune(r)
		} else if r <= 0xffff {
			fmt.Fprintf(&out, `\u%04x`, r)
		} else {
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&out, `\u%04x\u%04x`, hi, lo)
		}
	}
	return out.String()
}

// Quote reuses exact text16 quoting, adding only Python ensure_ascii escapes.
func Quote(text string) string { return quote(text, true) }

func scalar(value any, ascii bool) string {
	switch value := value.(type) {
	case nil:
		return "null"
	case bool:
		if value {
			return "true"
		}
		return "false"
	case string:
		return quote(value, ascii)
	default:
		panic("Auth presentation requires string, bool or null fields")
	}
}

func JSON(value Object) string {
	fields := make([]string, len(value))
	for i, field := range value {
		fields[i] = quote(field.Name, true) + ": " + scalar(field.Value, true)
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// List follows json.dumps(entries, indent=2, ensure_ascii=False), retaining
// source entry/field order and literal <>&. Callers add one terminal newline.
func List(entries []Object) string {
	if len(entries) == 0 {
		return "[]"
	}
	objects := make([]string, len(entries))
	for i, entry := range entries {
		fields := make([]string, len(entry))
		for j, field := range entry {
			fields[j] = "    " + quote(field.Name, false) + ": " + scalar(field.Value, false)
		}
		objects[i] = "  {\n" + strings.Join(fields, ",\n") + "\n  }"
	}
	return "[\n" + strings.Join(objects, ",\n") + "\n]"
}
