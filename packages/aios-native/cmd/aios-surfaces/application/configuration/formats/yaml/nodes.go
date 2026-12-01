package yaml

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	nativeyaml "go.yaml.in/yaml/v3"
)

func (d *document) createNode(value *values.Value) *nativeyaml.Node {
	seen, anchors := map[*values.Value]*nativeyaml.Node{}, map[string]bool{}
	var collect func(*nativeyaml.Node)
	collect = func(node *nativeyaml.Node) {
		if node == nil || node.Kind == nativeyaml.AliasNode {
			return
		}
		if node.Anchor != "" {
			anchors[node.Anchor] = true
		}
		for _, child := range node.Content {
			collect(child)
		}
	}
	collect(d.root)
	counter := 0
	var build func(*values.Value) *nativeyaml.Node
	build = func(value *values.Value) *nativeyaml.Node {
		if value == nil || value.Kind == values.Null || value.Kind == values.Undefined {
			return &nativeyaml.Node{Kind: nativeyaml.ScalarNode, Tag: "!!null", Value: "null"}
		}
		if previous := seen[value]; previous != nil {
			if previous.Anchor == "" {
				for {
					counter++
					name := "a" + strconv.Itoa(counter)
					if !anchors[name] {
						previous.Anchor = name
						anchors[name] = true
						break
					}
				}
			}
			return &nativeyaml.Node{Kind: nativeyaml.AliasNode, Value: previous.Anchor, Alias: previous}
		}
		node := &nativeyaml.Node{Kind: nativeyaml.ScalarNode}
		switch value.Kind {
		case values.String:
			node.Tag, node.Value = "!!str", value.Text
			if strings.Contains(value.Text, "\n") {
				node.Style = nativeyaml.LiteralStyle
			}
		case values.Boolean:
			node.Tag, node.Value = "!!bool", strconv.FormatBool(value.Bool)
		case values.Number:
			node.Tag = "!!float"
			if math.Trunc(value.Numeric) == value.Numeric {
				node.Tag = "!!int"
			}
			switch {
			case math.IsNaN(value.Numeric):
				node.Value = ".nan"
			case math.IsInf(value.Numeric, 1):
				node.Value = ".inf"
			case math.IsInf(value.Numeric, -1):
				node.Value = "-.inf"
			case value.Numeric == 0 && math.Signbit(value.Numeric):
				node.Value = "-0"
			default:
				node.Value = text16.FiniteNumberString(value.Numeric)
			}
		case values.Array:
			node.Kind, node.Tag = nativeyaml.SequenceNode, "!!seq"
			seen[value] = node
			for _, item := range value.Items {
				node.Content = append(node.Content, build(item))
			}
		case values.Object:
			node.Kind, node.Tag = nativeyaml.MappingNode, "!!map"
			seen[value] = node
			for _, key := range value.Keys() {
				node.Content = append(node.Content, scalarKey(key), build(value.Get(key)))
			}
		}
		return node
	}
	return build(value)
}
func (d *document) set(path []string, value *nativeyaml.Node) error {
	if len(path) == 0 {
		d.root.Content = []*nativeyaml.Node{value}
		return nil
	}
	if d.contents() == nil {
		d.root.Kind = nativeyaml.DocumentNode
		d.root.Content = []*nativeyaml.Node{mapping()}
	}
	cursor := d.contents()
	for index, key := range path {
		if cursor.Kind == nativeyaml.SequenceNode {
			at, err := strconv.Atoi(key)
			if err != nil || at < 0 {
				return fmt.Errorf("Expected a valid index, not %s.", key)
			}
			for len(cursor.Content) <= at {
				cursor.Content = append(cursor.Content, &nativeyaml.Node{Kind: nativeyaml.ScalarNode, Tag: "!!null", Value: "null"})
			}
			if index == len(path)-1 {
				cursor.Content[at] = value
				return nil
			}
			cursor = cursor.Content[at]
			continue
		}
		if cursor.Kind != nativeyaml.MappingNode {
			if index == 0 {
				return fmt.Errorf("Expected a YAML collection as document contents")
			}
			return fmt.Errorf("Expected YAML collection at %s. Remaining path: %s", strings.Join(path[:index], "."), strings.Join(path[index:], "."))
		}
		found := -1
		for i := 0; i+1 < len(cursor.Content); i += 2 {
			if cursor.Content[i].Value == key {
				found = i
				break
			}
		}
		if index == len(path)-1 {
			if found < 0 {
				cursor.Content = append(cursor.Content, scalarKey(key), value)
			} else {
				cursor.Content[found+1] = value
			}
			return nil
		}
		if found < 0 {
			next := mapping()
			cursor.Content = append(cursor.Content, scalarKey(key), next)
			cursor = next
		} else {
			cursor = cursor.Content[found+1]
		}
	}
	return nil
}
