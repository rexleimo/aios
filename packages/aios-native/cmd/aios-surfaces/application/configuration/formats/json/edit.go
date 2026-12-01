package json

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Document struct{}

func (Document) Parseable(text string) error { _, err := values.Parse([]byte(text)); return err }
func (Document) Read(text string, path []string) (formats.ReadResult, error) {
	if _, err := values.Parse([]byte(text)); err != nil {
		return formats.ReadResult{}, err
	}
	bucket := FindBucketStart(text, path)
	entries := values.NewObject()
	if bucket < 0 {
		return formats.ReadResult{Found: false, Entries: entries}, nil
	}
	members, err := ScanObjectMembers(text, bucket)
	if err != nil {
		return formats.ReadResult{}, err
	}
	for _, member := range members {
		value, err := values.Parse([]byte(text[member.ValueStart:member.ValueEnd]))
		if err != nil {
			value = &values.Value{Kind: values.Null}
		}
		if member.Key != "__proto__" {
			entries.Set(member.Key, value)
		}
	}
	return formats.ReadResult{Found: true, Entries: entries}, nil
}

var nestedIndent = regexp.MustCompile(`\n([\t\r\n ]+)"`)

func indentation(text string, bucket int) (string, string, error) {
	members, err := ScanObjectMembers(text, bucket)
	if err != nil {
		return "", "", err
	}
	anchor := bucket
	if len(members) > 0 {
		anchor = members[0].KeyStart
	}
	lineStart := strings.LastIndexByte(text[:anchor], '\n') + 1
	segment := text[lineStart:anchor]
	leading := len(segment) - len(strings.TrimLeftFunc(segment, text16.IsSpace))
	lineIndent := segment[:leading]
	if len(members) == 0 {
		return lineIndent + "  ", "  ", nil
	}
	first := members[0]
	match := nestedIndent.FindStringSubmatch(text[first.ValueStart:first.ValueEnd])
	if len(match) > 1 && len(match[1]) > len(lineIndent) {
		return lineIndent, match[1][len(lineIndent):], nil
	}
	unit := "  "
	if len(lineIndent)%4 == 0 && strings.ContainsRune(lineIndent, '\t') {
		unit = "\t"
	}
	return lineIndent, unit, nil
}
func serialize(value *values.Value, memberIndent, unit string) (string, error) {
	raw, err := value.Encode(unit, false)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(raw), "\n", "\n"+memberIndent), nil
}
func quote(value string) string { raw, _ := text16.Quote(value); return string(raw) }
func (document Document) Insert(text string, path []string, name string, value *values.Value) (formats.EditResult, error) {
	if text == "" {
		text = "{}\n"
	}
	base := text
	bucket := FindBucketStart(base, path)
	if bucket < 0 {
		root := strings.IndexByte(base, '{')
		if root < 0 {
			return formats.EditResult{}, fmt.Errorf("not a JSON object")
		}
		rootEnd, err := ScanValueEnd(base, root)
		if err != nil {
			return formats.EditResult{}, err
		}
		rootEnd--
		members, err := ScanObjectMembers(base, root)
		if err != nil {
			return formats.EditResult{}, err
		}
		memberIndent, _, err := indentation(base, root)
		if err != nil {
			return formats.EditResult{}, err
		}
		bucketText := ""
		for i := len(path) - 1; i >= 0; i-- {
			bucketText = quote(path[i]) + ": {" + bucketText + "}"
		}
		anchor, comma := rootEnd, ""
		if len(members) > 0 {
			anchor, comma = members[len(members)-1].ValueEnd, ","
		}
		base = base[:anchor] + comma + "\n" + memberIndent + strings.ReplaceAll(bucketText, "\n", "\n"+memberIndent) + base[anchor:]
		if FindBucketStart(base, path) < 0 {
			return formats.EditResult{}, fmt.Errorf("failed to create bucket")
		}
		result, err := document.Insert(base, path, name, value)
		result.CreatedBucket = true
		return result, err
	}
	members, err := ScanObjectMembers(base, bucket)
	if err != nil {
		return formats.EditResult{}, err
	}
	memberIndent, unit, err := indentation(base, bucket)
	if err != nil {
		return formats.EditResult{}, err
	}
	valueText, err := serialize(value, memberIndent, unit)
	if err != nil {
		return formats.EditResult{}, err
	}
	for _, member := range members {
		if member.Key == name {
			next := base[:member.ValueStart] + valueText + base[member.ValueEnd:]
			return formats.EditResult{Text: next, Replaced: true, Changed: next != text}, nil
		}
	}
	if len(members) == 0 {
		end, err := ScanValueEnd(base, bucket)
		if err != nil {
			return formats.EditResult{}, err
		}
		parentIndent := len(memberIndent) - len(unit)
		if parentIndent < 0 {
			parentIndent = 0
		}
		next := base[:bucket+1] + "\n" + memberIndent + quote(name) + ": " + valueText + "\n" + memberIndent[:parentIndent] + "}" + base[end:]
		return formats.EditResult{Text: next, Changed: next != text}, nil
	}
	anchor := members[len(members)-1].ValueEnd
	next := base[:anchor] + ",\n" + memberIndent + quote(name) + ": " + valueText + base[anchor:]
	return formats.EditResult{Text: next, Changed: next != text}, nil
}
func (document Document) Replace(text string, path []string, name string, value *values.Value) (formats.EditResult, error) {
	before, err := document.Read(text, path)
	if err != nil {
		return formats.EditResult{}, err
	}
	if before.Entries.Get(name) == nil {
		return formats.EditResult{}, fmt.Errorf("entry-not-found")
	}
	return document.Insert(text, path, name, value)
}
func (Document) Remove(text string, path []string, name string) (formats.EditResult, error) {
	bucket := FindBucketStart(text, path)
	if bucket < 0 {
		return formats.EditResult{Text: text, Reason: "bucket-not-found"}, nil
	}
	members, err := ScanObjectMembers(text, bucket)
	if err != nil {
		return formats.EditResult{}, err
	}
	index := -1
	for i, member := range members {
		if member.Key == name {
			index = i
			break
		}
	}
	if index < 0 {
		return formats.EditResult{Text: text, Reason: "entry-not-found"}, nil
	}
	target, next := members[index], ""
	if len(members) == 1 {
		end, err := ScanValueEnd(text, bucket)
		if err != nil {
			return formats.EditResult{}, err
		}
		next = text[:bucket+1] + text[end-1:]
	} else if index < len(members)-1 {
		next = text[:target.KeyStart] + text[members[index+1].KeyStart:]
	} else {
		next = text[:members[index-1].ValueEnd] + text[target.ValueEnd:]
	}
	remaining := FindBucketStart(next, path)
	residue := ""
	if remaining >= 0 {
		after, err := ScanObjectMembers(next, remaining)
		if err == nil && len(after) == 0 {
			residue = "empty-bucket"
		}
	}
	return formats.EditResult{Text: next, Changed: true, Residue: residue}, nil
}
