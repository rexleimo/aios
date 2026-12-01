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

func (d *document) toValue(node *nativeyaml.Node, seen map[*nativeyaml.Node]*values.Value) (*values.Value, error) {
	if node == nil {
		return nil, nil
	}
	if result := seen[node]; result != nil {
		return result, nil
	}
	if node.Kind == nativeyaml.AliasNode {
		if node.Alias == nil {
			return nil, &values.Fault{Name: "ReferenceError", Message: "Unresolved alias (the anchor must be set before the alias): " + node.Value}
		}
		return d.toValue(node.Alias, seen)
	}
	switch node.Kind {
	case nativeyaml.MappingNode:
		result := values.NewObject()
		seen[node] = result
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, err := d.toValue(node.Content[i], seen)
			if err != nil {
				return nil, err
			}
			value, err := d.toValue(node.Content[i+1], seen)
			if err != nil {
				return nil, err
			}
			result.Set(key.CoerceString(), value)
		}
		return result, nil
	case nativeyaml.SequenceNode:
		result := values.NewArray()
		seen[node] = result
		for _, item := range node.Content {
			value, err := d.toValue(item, seen)
			if err != nil {
				return nil, err
			}
			result.Items = append(result.Items, value)
		}
		return result, nil
	case nativeyaml.ScalarNode:
		quoted := node.Style&(nativeyaml.DoubleQuotedStyle|nativeyaml.SingleQuotedStyle|nativeyaml.LiteralStyle|nativeyaml.FoldedStyle) != 0
		explicit := node.Style&nativeyaml.TaggedStyle != 0
		if quoted && !explicit || node.Tag == "!!str" && explicit {
			return values.NewString(node.Value), nil
		}
		text, lower := node.Value, strings.ToLower(node.Value)
		if node.Tag == "!!null" {
			return &values.Value{Kind: values.Null}, nil
		}
		if text == "true" || text == "True" || text == "TRUE" || text == "false" || text == "False" || text == "FALSE" {
			return values.NewBool(lower == "true"), nil
		}
		if d.version == "1.1" || explicit && node.Tag == "!!bool" {
			switch lower {
			case "y", "yes", "on":
				return values.NewBool(true), nil
			case "n", "no", "off":
				return values.NewBool(false), nil
			}
		}
		if node.Tag == "!!float" || node.Tag == "!!int" {
			if d.version != "1.1" && !explicit && (strings.Contains(text, "_") || strings.HasPrefix(text, "0b") || strings.HasPrefix(text, "+0x") || strings.HasPrefix(text, "-0x") || strings.HasPrefix(text, "+0o") || strings.HasPrefix(text, "-0o")) {
				return values.NewString(text), nil
			}
			clean := strings.ReplaceAll(text, "_", "")
			negative := strings.HasPrefix(clean, "-")
			unsigned := strings.TrimPrefix(strings.TrimPrefix(clean, "-"), "+")
			switch strings.ToLower(clean) {
			case ".nan":
				return values.NewNumber(math.NaN()), nil
			case ".inf", "+.inf":
				return values.NewNumber(math.Inf(1)), nil
			case "-.inf":
				return values.NewNumber(math.Inf(-1)), nil
			}
			base, digits := 10, unsigned
			if strings.HasPrefix(unsigned, "0x") {
				base, digits = 16, unsigned[2:]
			} else if strings.HasPrefix(unsigned, "0o") {
				base, digits = 8, unsigned[2:]
			} else if strings.HasPrefix(unsigned, "0b") {
				base, digits = 2, unsigned[2:]
			} else if d.version == "1.1" && len(unsigned) > 1 && unsigned[0] == '0' && !strings.ContainsAny(unsigned, ".eE") {
				base, digits = 8, unsigned[1:]
			}
			if base != 10 {
				number, err := strconv.ParseUint(digits, base, 64)
				if err == nil {
					value := float64(number)
					if negative {
						value = -value
					}
					return values.NewNumber(value), nil
				}
			}
			if number := text16.ParseNumber(clean); !math.IsNaN(number) {
				return values.NewNumber(number), nil
			}
		}
		return values.NewString(text), nil
	default:
		return nil, fmt.Errorf("unsupported YAML node kind: %d", node.Kind)
	}
}
func (d *document) uniqueKeys() error {
	var walk func(*nativeyaml.Node) error
	walk = func(node *nativeyaml.Node) error {
		if node.Kind == nativeyaml.AliasNode {
			return nil
		}
		if node.Kind == nativeyaml.MappingNode {
			keys := []*values.Value{}
			for i := 0; i+1 < len(node.Content); i += 2 {
				key, err := d.toValue(node.Content[i], map[*nativeyaml.Node]*values.Value{})
				if err != nil {
					return err
				}
				for _, previous := range keys {
					if values.Equal(key, previous) {
						return fmt.Errorf("yaml-parse-failed: %s", pretty(d.raw, "Map keys must be unique", node.Content[i].Line, node.Content[i].Column))
					}
				}
				keys = append(keys, key)
			}
		}
		for _, child := range node.Content {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(d.root)
}
