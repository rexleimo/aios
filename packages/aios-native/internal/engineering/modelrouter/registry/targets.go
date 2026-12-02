package registry

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type Target struct{ Kind, ID, Ref string }

func invalid(message string) { Fail(message, "INVALID_TARGET", 400) }
func Component(id string) string {
	if !utf8.ValidString(id) {
		invalid("Invalid Unicode in target ID")
	}
	var out strings.Builder
	for _, char := range []byte(id) {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || strings.ContainsRune("-_.!~*'()", rune(char)) {
			out.WriteByte(char)
		} else {
			fmt.Fprintf(&out, "%%%02X", char)
		}
	}
	return out.String()
}
func EncodeID(id string) string {
	if id == "" || utf8.RuneCountInString(id) > 512 {
		invalid("A nonempty target ID of at most 512 characters is required")
	}
	for _, r := range id {
		if r < 32 || r == 127 {
			invalid("A nonempty target ID of at most 512 characters is required")
		}
	}
	return Component(id)
}

var escapes = regexp.MustCompile(`%[0-9a-fA-F]{2}`)

func decodeID(encoded string) string {
	decoded, err := url.PathUnescape(encoded)
	if err != nil || !utf8.ValidString(decoded) {
		invalid("Target IDs must use encodeURIComponent encoding")
	}
	canonical := ""
	func() {
		defer func() {
			if recover() != nil {
				canonical = ""
			}
		}()
		canonical = EncodeID(decoded)
	}()
	normalized := escapes.ReplaceAllStringFunc(encoded, strings.ToUpper)
	if canonical == "" || normalized != canonical {
		invalid("Target IDs must use encodeURIComponent encoding")
	}
	return decoded
}
func Reference(kind, id string) *Target {
	if kind == "auto" {
		return &Target{Kind: kind, Ref: "auto"}
	}
	if kind != "model" && kind != "group" {
		invalid("Unknown target kind")
	}
	return &Target{kind, id, kind + ":" + EncodeID(id)}
}
func Persisted(value, registry p.Value) *Target {
	version := registry.Get("targetRefVersion")
	if version.Kind != p.Missing && (version.Kind != p.NumberKind || version.Num != 1) {
		invalid("Unsupported target reference version")
	}
	if value.Nullish() || value.Kind == p.StringKind && value.Text == "" {
		return nil
	}
	if value.Kind != p.StringKind {
		invalid("Target reference must be a string")
	}
	if version.Kind == p.NumberKind && version.Num == 1 {
		if value.Text == "auto" {
			return Reference("auto", "")
		}
		for _, kind := range []string{"model", "group"} {
			if strings.HasPrefix(value.Text, kind+":") {
				return Reference(kind, decodeID(strings.TrimPrefix(value.Text, kind+":")))
			}
		}
	}
	return Reference("model", value.Text)
}
func Wire(value p.Value) *Target {
	if value.Nullish() || value.Kind == p.StringKind && value.Text == "" {
		return nil
	}
	if value.Kind != p.StringKind {
		invalid("model must be a string")
	}
	if value.Text == "aios-auto" {
		return Reference("auto", "")
	}
	for _, kind := range []string{"model", "group"} {
		prefix := "aios/" + kind + "/"
		if strings.HasPrefix(value.Text, prefix) {
			return Reference(kind, decodeID(value.Text[len(prefix):]))
		}
	}
	if value.Text == "aios" || strings.HasPrefix(value.Text, "aios/") || strings.HasPrefix(value.Text, "aios-") {
		invalid("Unknown reserved AIOS target")
	}
	return nil
}
func (t *Target) Wire() string {
	if t.Kind == "auto" {
		return "aios-auto"
	}
	return "aios/" + t.Kind + "/" + EncodeID(t.ID)
}
