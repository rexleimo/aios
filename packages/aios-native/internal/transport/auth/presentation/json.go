// Package presentation owns Auth's bounded Python JSON text presentation, not
// JSON-RPC framing/parsing or a general Python serializer.
package presentation

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type Field struct {
	Name  string
	Value any
}

type Object []Field

func quote(text string, ascii bool) string {
	if !utf8.ValidString(text) {
		// Auth constructs strings from validated JSON/OS UTF-8. Invalid strings
		// must not turn a diagnostic into an accidental secret-bearing error.
		return `""`
	}
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range text {
		switch r {
		case '"', '\\':
			out.WriteByte('\\')
			out.WriteByte(byte(r))
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&out, `\u%04x`, r)
			} else if !ascii || r < 0x7f {
				out.WriteRune(r)
			} else if r <= 0xffff {
				fmt.Fprintf(&out, `\u%04x`, r)
			} else {
				hi, lo := utf16.EncodeRune(r)
				fmt.Fprintf(&out, `\u%04x\u%04x`, hi, lo)
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}

// Quote formats a JSON string with Python ensure_ascii escaping and literal <>&.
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
