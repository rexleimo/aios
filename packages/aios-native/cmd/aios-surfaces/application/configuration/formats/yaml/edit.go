package yaml

import (
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	nativeyaml "go.yaml.in/yaml/v3"
)

func (d Document) Insert(raw string, path []string, name string, entry *values.Value) (formats.EditResult, error) {
	parsed, err := d.load(raw)
	if err != nil {
		return formats.EditResult{}, err
	}
	bucket := parsed.lookup(path)
	created := false
	if bucket == nil || bucket.Kind == nativeyaml.ScalarNode && bucket.Tag == "!!null" {
		if err := parsed.set(path, mapping()); err != nil {
			return formats.EditResult{}, err
		}
		bucket = parsed.lookup(path)
		created = true
	}
	value, err := parsed.toValue(bucket, map[*nativeyaml.Node]*values.Value{})
	if err != nil {
		return formats.EditResult{}, err
	}
	if value == nil || value.Kind != values.Object {
		return formats.EditResult{}, fmt.Errorf("landing-bucket-not-a-map")
	}
	if value.Get(name) != nil {
		return formats.EditResult{}, fmt.Errorf("entry-exists")
	}
	full := append(append([]string{}, path...), name)
	if err := parsed.set(full, parsed.createNode(entry)); err != nil {
		return formats.EditResult{}, err
	}
	text, err := parsed.render()
	return formats.EditResult{Text: text, Changed: text != raw, CreatedBucket: created}, err
}
func (d Document) Replace(raw string, path []string, name string, entry *values.Value) (formats.EditResult, error) {
	parsed, err := d.load(raw)
	if err != nil {
		return formats.EditResult{}, err
	}
	if parsed.contents() == nil {
		return formats.EditResult{}, fmt.Errorf("yaml-document-empty")
	}
	bucket := parsed.lookup(path)
	value, err := parsed.toValue(bucket, map[*nativeyaml.Node]*values.Value{})
	if err != nil {
		return formats.EditResult{}, err
	}
	if value == nil || value.Kind != values.Object {
		return formats.EditResult{}, fmt.Errorf("landing-bucket-not-a-map")
	}
	if value.Get(name) == nil {
		return formats.EditResult{}, fmt.Errorf("entry-not-found")
	}
	full := append(append([]string{}, path...), name)
	if err := parsed.set(full, parsed.createNode(entry)); err != nil {
		return formats.EditResult{}, err
	}
	text, err := parsed.render()
	return formats.EditResult{Text: text, Changed: text != raw, Replaced: true}, err
}
func (d Document) Remove(raw string, path []string, name string) (formats.EditResult, error) {
	parsed, err := d.load(raw)
	if err != nil {
		return formats.EditResult{}, err
	}
	if parsed.contents() == nil {
		return formats.EditResult{}, fmt.Errorf("yaml-document-empty")
	}
	bucket := parsed.lookup(path)
	value, err := parsed.toValue(bucket, map[*nativeyaml.Node]*values.Value{})
	if err != nil {
		return formats.EditResult{}, err
	}
	if value == nil || value.Kind != values.Object {
		return formats.EditResult{Text: raw, Reason: "bucket-not-found"}, nil
	}
	if value.Get(name) == nil {
		return formats.EditResult{Text: raw, Reason: "entry-not-found"}, nil
	}
	if bucket.Kind != nativeyaml.MappingNode {
		return formats.EditResult{}, fmt.Errorf("Expected YAML collection at requested path")
	}
	for i := 0; i+1 < len(bucket.Content); i += 2 {
		if bucket.Content[i].Value == name {
			bucket.Content = append(bucket.Content[:i], bucket.Content[i+2:]...)
			break
		}
	}
	text, err := parsed.render()
	residue := ""
	if len(bucket.Content) == 0 {
		residue = "empty-bucket"
	}
	return formats.EditResult{Text: text, Changed: true, Residue: residue}, err
}
