// Package yaml combines the authenticated Go parser's real node graph with the
// source Document API's schema and presentation rules. No Node parser runs here.
package yaml

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	nativeyaml "go.yaml.in/yaml/v3"
)

type Document struct{ Profile string }
type document struct {
	root      *nativeyaml.Node
	raw       string
	version   string
	directive string
}

func (d Document) load(raw string) (*document, error) {
	if d.Profile != "" && d.Profile != "yaml.lock.2.9.0" && d.Profile != "yaml.local.2.9.1" {
		return nil, fmt.Errorf("unsupported YAML oracle profile: %s", d.Profile)
	}
	if raw == "" {
		raw = "{}\n"
	}
	version, directive, parsed := "1.2", "", raw
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(line, "%YAML ") {
			version = strings.TrimSpace(strings.TrimPrefix(line, "%YAML "))
			directive = strings.TrimSuffix(line, "\r")
			// The published parser admits a1.1 directive. Syntax remains its job;
			// the explicit original1.2 schema is resolved below from scalar spelling.
			if version == "1.2" {
				parsed = strings.Replace(parsed, line, "%YAML 1.1", 1)
			}
			break
		}
		if strings.TrimSpace(line) == "---" || strings.TrimSpace(line) != "" && !strings.HasPrefix(strings.TrimSpace(line), "#") && !strings.HasPrefix(line, "%") {
			break
		}
	}
	decoder := nativeyaml.NewDecoder(strings.NewReader(parsed))
	var root nativeyaml.Node
	if err := decoder.Decode(&root); err != nil && !errors.Is(err, io.EOF) {
		return nil, parserFailure(raw, err)
	}
	var extra nativeyaml.Node
	if err := decoder.Decode(&extra); err == nil && len(extra.Content) > 0 {
		return nil, fmt.Errorf("yaml-parse-failed: %s", pretty(raw, "Source contains multiple documents; please use YAML.parseAllDocuments()", extra.Line, extra.Column))
	} else if err != nil && !errors.Is(err, io.EOF) {
		return nil, parserFailure(raw, err)
	}
	result := &document{root: &root, raw: raw, version: version, directive: directive}
	if err := result.uniqueKeys(); err != nil {
		return nil, err
	}
	return result, nil
}
func (d Document) Parseable(raw string) error {
	_, err := d.Read(raw, []string{"__rex_absent_probe__"})
	return err
}
func (d *document) contents() *nativeyaml.Node {
	if len(d.root.Content) == 0 {
		return nil
	}
	return d.root.Content[0]
}
func mapping() *nativeyaml.Node { return &nativeyaml.Node{Kind: nativeyaml.MappingNode, Tag: "!!map"} }
func scalarKey(key string) *nativeyaml.Node {
	return &nativeyaml.Node{Kind: nativeyaml.ScalarNode, Tag: "!!str", Value: key}
}
func (d *document) lookup(path []string) *nativeyaml.Node {
	node := d.contents()
	for _, key := range path {
		if node != nil && node.Kind == nativeyaml.AliasNode {
			node = node.Alias
		}
		if node == nil || node.Kind != nativeyaml.MappingNode {
			return nil
		}
		next := (*nativeyaml.Node)(nil)
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == key {
				next = node.Content[i+1]
				break
			}
		}
		node = next
	}
	return node
}
func (d Document) Read(raw string, path []string) (formats.ReadResult, error) {
	parsed, err := d.load(raw)
	if err != nil {
		return formats.ReadResult{}, err
	}
	node := parsed.lookup(path)
	if node == nil {
		return formats.ReadResult{Entries: values.NewObject()}, nil
	}
	value, err := parsed.toValue(node, map[*nativeyaml.Node]*values.Value{})
	if err != nil {
		return formats.ReadResult{}, err
	}
	if value == nil || value.Kind != values.Object {
		return formats.ReadResult{Entries: values.NewObject()}, nil
	}
	return formats.ReadResult{Found: true, Entries: value}, nil
}
