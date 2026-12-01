package toml

import (
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Document struct{}

func splitLines(raw string) (bool, string, []string) {
	hasCRLF := strings.Contains(raw, "\r\n")
	if hasCRLF && strings.Contains(strings.ReplaceAll(raw, "\r\n", ""), "\n") {
		return true, "\n", []string{}
	}
	eol := "\n"
	if hasCRLF {
		eol = "\r\n"
	}
	return false, eol, strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
}
func isHeader(line string) bool {
	line = text16.TrimSpace(line)
	return len(line) > 2 && line[0] == '[' && line[len(line)-1] == ']' && !strings.ContainsAny(line, "\r\n")
}
func headerFor(path []string, name string) string {
	segments := append(append([]string{}, path...), name)
	for i := range segments {
		segments[i] = FormatKey(segments[i])
	}
	return "[" + strings.Join(segments, ".") + "]"
}
func locate(lines []string, header string) (int, int) {
	start := -1
	for i, line := range lines {
		if text16.TrimSpace(line) == header {
			start = i
			break
		}
	}
	if start < 0 {
		return -1, -1
	}
	for i := start + 1; i < len(lines); i++ {
		if isHeader(lines[i]) && !strings.HasPrefix(text16.TrimSpace(lines[i]), header[:len(header)-1]+".") {
			return start, i
		}
	}
	return start, len(lines)
}
func (Document) Parseable(string) error { return nil }
func (Document) Read(raw string, path []string) (formats.ReadResult, error) {
	_, _, lines := splitLines(raw)
	formatted := make([]string, len(path))
	for i, segment := range path {
		formatted[i] = FormatKey(segment)
	}
	prefix := "[" + strings.Join(formatted, ".") + "."
	entries := values.NewObject()
	current, subKey := "", ""
	for _, line := range lines {
		trimmed := text16.TrimSpace(line)
		if isHeader(trimmed) {
			inside := strings.HasPrefix(trimmed, prefix) && strings.HasSuffix(trimmed, "]")
			segments := []string{}
			if inside {
				inner := trimmed[len(prefix) : len(trimmed)-1]
				if inner != "" {
					segments = strings.Split(inner, ".")
					for i := range segments {
						segments[i] = unquoteKey(segments[i])
					}
				}
			}
			if inside && len(segments) == 1 {
				current, subKey = segments[0], ""
				if entries.Get(current) == nil && current != "__proto__" {
					entries.Set(current, values.NewObject())
				}
				continue
			}
			if inside && len(segments) == 2 && entries.Get(segments[0]).Truthy() {
				current, subKey = segments[0], segments[1]
				if entries.Get(current).Get(subKey) == nil && subKey != "__proto__" {
					entries.Get(current).Set(subKey, values.NewObject())
				}
				continue
			}
			current, subKey = "", ""
			continue
		}
		if current == "" || entries.Get(current) == nil {
			continue
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq <= 0 {
			continue
		}
		key := unquoteKey(text16.TrimSpace(trimmed[:eq]))
		value := ParseValue(trimmed[eq+1:])
		if key == "__proto__" {
			continue
		}
		if subKey != "" {
			bucket := entries.Get(current).Get(subKey)
			if bucket != nil && bucket.Kind == values.Object {
				bucket.Set(key, value)
			}
			continue
		}
		existing := entries.Get(current).Get(key)
		if existing != nil && existing.Kind == values.Object && value.Kind == values.Object {
			merged := existing.Clone()
			for _, name := range value.Keys() {
				merged.Set(name, value.Get(name))
			}
			value = merged
		}
		entries.Get(current).Set(key, value)
	}
	return formats.ReadResult{Found: len(entries.Members) > 0, Entries: entries}, nil
}
func sectionLines(header string, entry *values.Value) ([]string, error) {
	lines, subTables := []string{header}, []values.Member{}
	for _, key := range entry.Keys() {
		value := entry.Get(key)
		if value != nil && value.Kind == values.Object {
			subTables = append(subTables, values.Field(key, value))
		} else {
			lines = append(lines, FormatKey(key)+" = "+FormatValue(value))
		}
	}
	for _, sub := range subTables {
		for _, member := range sub.Value.Members {
			if member.Value != nil && member.Value.Kind == values.Object {
				return nil, fmt.Errorf("toml-nested-too-deep")
			}
		}
		lines = append(lines, "", "["+header[1:len(header)-1]+"."+FormatKey(sub.Key)+"]")
		for _, key := range sub.Value.Keys() {
			lines = append(lines, FormatKey(key)+" = "+FormatValue(sub.Value.Get(key)))
		}
	}
	return lines, nil
}
func (Document) Insert(raw string, path []string, name string, entry *values.Value) (formats.EditResult, error) {
	mixed, eol, lines := splitLines(raw)
	if mixed {
		return formats.EditResult{}, fmt.Errorf("mixed-newlines")
	}
	header := headerFor(path, name)
	if start, _ := locate(lines, header); start >= 0 {
		return formats.EditResult{}, fmt.Errorf("entry-exists")
	}
	body, err := sectionLines(header, entry)
	if err != nil {
		return formats.EditResult{}, err
	}
	next := append([]string{}, lines...)
	if raw == "" {
		next = nil
	} else {
		for len(next) > 0 && next[len(next)-1] == "" {
			next = next[:len(next)-1]
		}
		if len(next) > 0 {
			next = append(next, "")
		}
	}
	next = append(next, body...)
	next = append(next, "")
	text := strings.Join(next, eol)
	return formats.EditResult{Text: text, Changed: text != raw}, nil
}
func (Document) Replace(raw string, path []string, name string, entry *values.Value) (formats.EditResult, error) {
	mixed, eol, lines := splitLines(raw)
	if mixed {
		return formats.EditResult{}, fmt.Errorf("mixed-newlines")
	}
	header := headerFor(path, name)
	start, end := locate(lines, header)
	if start < 0 {
		return formats.EditResult{}, fmt.Errorf("entry-not-found")
	}
	body, err := sectionLines(header, entry)
	if err != nil {
		return formats.EditResult{}, err
	}
	next := append(append(append([]string{}, lines[:start]...), body...), lines[end:]...)
	text := strings.Join(next, eol)
	return formats.EditResult{Text: text, Replaced: true, Changed: text != raw}, nil
}
func (Document) Remove(raw string, path []string, name string) (formats.EditResult, error) {
	mixed, eol, lines := splitLines(raw)
	if mixed {
		return formats.EditResult{Text: raw, Reason: "mixed-newlines"}, nil
	}
	start, end := locate(lines, headerFor(path, name))
	if start < 0 {
		return formats.EditResult{Text: raw, Reason: "entry-not-found"}, nil
	}
	if start > 0 && text16.TrimSpace(lines[start-1]) == "" {
		start--
	}
	next := append(append([]string{}, lines[:start]...), lines[end:]...)
	if end == len(lines) {
		for len(next) > 0 && next[len(next)-1] == "" {
			next = next[:len(next)-1]
		}
		if len(next) > 0 {
			next = append(next, "")
		}
	}
	return formats.EditResult{Text: strings.Join(next, eol), Changed: true}, nil
}
