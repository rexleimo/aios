package json

import (
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func rootLeaf(text, path string) *Member {
	cursor := strings.IndexByte(text, '{')
	if cursor < 0 {
		return nil
	}
	segments := strings.Split(path, ".")
	for depth, segment := range segments {
		members, err := ScanObjectMembers(text, cursor)
		if err != nil {
			return nil
		}
		found := false
		for _, member := range members {
			if member.Key == segment {
				if depth == len(segments)-1 {
					copy := member
					return &copy
				}
				if text[member.ValueStart] != '{' {
					return nil
				}
				cursor = member.ValueStart
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	return nil
}
func (Document) HasRootKey(text, path string) bool { return rootLeaf(text, path) != nil }
func (document Document) EnsureRootKey(text, dotted string, value *values.Value) (string, bool, error) {
	if text == "" {
		text = "{}\n"
	}
	if rootLeaf(text, dotted) != nil || value == nil || value.Kind == values.Undefined {
		return text, false, nil
	}
	base := text
	cursor := strings.IndexByte(base, '{')
	if cursor < 0 {
		return "", false, fmt.Errorf("not a JSON object")
	}
	segments := strings.Split(dotted, ".")
	for depth, segment := range segments {
		members, err := ScanObjectMembers(base, cursor)
		if err != nil {
			return "", false, err
		}
		hit := (*Member)(nil)
		for _, member := range members {
			if member.Key == segment {
				copy := member
				hit = &copy
				break
			}
		}
		leaf := depth == len(segments)-1
		if hit != nil {
			if !leaf && base[hit.ValueStart] != '{' {
				return "", false, fmt.Errorf("root-key-not-an-object: %s", strings.Join(segments[:depth+1], "."))
			}
			cursor = hit.ValueStart
			continue
		}
		memberValue := value
		if !leaf {
			memberValue = values.NewObject()
		}
		base, err = setMember(base, cursor, segment, memberValue)
		if err != nil {
			return "", false, err
		}
		if !leaf {
			cursor = FindBucketStart(base, segments[:depth+1])
			if cursor < 0 {
				return "", false, fmt.Errorf("root-key-create-failed: %s", strings.Join(segments[:depth+1], "."))
			}
		}
	}
	return base, true, nil
}
func setMember(text string, start int, name string, value *values.Value) (string, error) {
	members, err := ScanObjectMembers(text, start)
	if err != nil {
		return "", err
	}
	memberIndent, unit, err := indentation(text, start)
	if err != nil {
		return "", err
	}
	end, err := ScanValueEnd(text, start)
	if err != nil {
		return "", err
	}
	valueText, err := serialize(value, memberIndent, unit)
	if err != nil {
		return "", err
	}
	if len(members) == 0 {
		parent := len(memberIndent) - len(unit)
		if parent < 0 {
			parent = 0
		}
		return text[:start+1] + "\n" + memberIndent + quote(name) + ": " + valueText + "\n" + memberIndent[:parent] + "}" + text[end:], nil
	}
	anchor := members[len(members)-1].ValueEnd
	return text[:anchor] + ",\n" + memberIndent + quote(name) + ": " + valueText + text[anchor:], nil
}
func removeRootMember(text, dotted string) (string, error) {
	segments := strings.Split(dotted, ".")
	bucket := strings.IndexByte(text, '{')
	if len(segments) > 1 {
		bucket = FindBucketStart(text, segments[:len(segments)-1])
	}
	if bucket < 0 {
		return text, nil
	}
	members, err := ScanObjectMembers(text, bucket)
	if err != nil {
		return "", err
	}
	index := -1
	for i, member := range members {
		if member.Key == segments[len(segments)-1] {
			index = i
			break
		}
	}
	if index < 0 {
		return text, nil
	}
	if len(members) == 1 && bucket != strings.IndexByte(text, '{') {
		return removeRootMember(text, strings.Join(segments[:len(segments)-1], "."))
	}
	target := members[index]
	if len(members) == 1 {
		end, err := ScanValueEnd(text, bucket)
		if err != nil {
			return "", err
		}
		return text[:bucket+1] + text[end-1:], nil
	}
	if index < len(members)-1 {
		return text[:target.KeyStart] + text[members[index+1].KeyStart:], nil
	}
	return text[:members[index-1].ValueEnd] + text[target.ValueEnd:], nil
}
func (Document) DropRootKeys(text string, paths []string, expected *values.Value) (string, []string, error) {
	base := text
	dropped := []string{}
	for _, path := range paths {
		leaf := rootLeaf(base, path)
		if leaf == nil {
			continue
		}
		current, err := values.Parse([]byte(base[leaf.ValueStart:leaf.ValueEnd]))
		if err != nil || !values.Equal(current, expected.Get(path)) {
			continue
		}
		base, err = removeRootMember(base, path)
		if err != nil {
			return "", nil, err
		}
		dropped = append(dropped, path)
	}
	return base, dropped, nil
}
