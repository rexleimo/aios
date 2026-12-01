package yaml

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	nativeyaml "go.yaml.in/yaml/v3"
)

var coreAmbiguous = regexp.MustCompile(`^(?:~|null|Null|NULL|true|True|TRUE|false|False|FALSE|[-+]?[0-9]+|0o[0-7]+|0x[0-9a-fA-F]+|[-+]?(?:\.[0-9]+|[0-9]+\.[0-9]*)(?:[eE][-+]?[0-9]+)?|[-+]?[0-9]+[eE][-+]?[0-9]+|[-+]?\.(?:inf|Inf|INF)|\.nan|\.NaN|\.NAN)$`)

func plainString(text string, flow bool) bool {
	if text == "" || text16.TrimSpace(text) != text || strings.ContainsAny(text, "\n\r\t") || coreAmbiguous.MatchString(text) {
		return false
	}
	if strings.ContainsAny(text[:1], ",[]{}#&*!|>'\"%@`") || text == "-" || text == "?" || text == ":" || strings.HasPrefix(text, "- ") || strings.HasPrefix(text, "? ") || strings.HasPrefix(text, ": ") {
		return false
	}
	if strings.Contains(text, ": ") || strings.Contains(text, " #") || strings.HasSuffix(text, ":") || flow && strings.ContainsAny(text, ",[]{}") {
		return false
	}
	return true
}
func (d *document) scalar(node *nativeyaml.Node, flow bool) (string, error) {
	text, err := d.scalarText(node, flow)
	if node.Style&nativeyaml.TaggedStyle != 0 {
		tag := node.Tag
		if strings.HasPrefix(tag, "tag:yaml.org,2002:") {
			tag = "!!" + strings.TrimPrefix(tag, "tag:yaml.org,2002:")
		}
		text = tag + " " + text
	}
	return text, err
}
func (d *document) scalarText(node *nativeyaml.Node, flow bool) (string, error) {
	if node.Kind == nativeyaml.AliasNode {
		return "*" + node.Value, nil
	}
	value, err := d.toValue(node, map[*nativeyaml.Node]*values.Value{})
	if err != nil {
		return "", err
	}
	if node.Style&nativeyaml.SingleQuotedStyle != 0 {
		return "'" + strings.ReplaceAll(node.Value, "'", "''") + "'", nil
	}
	if node.Style&nativeyaml.DoubleQuotedStyle != 0 {
		raw, err := text16.Quote(node.Value)
		return string(raw), err
	}
	if value != nil && value.Kind == values.String {
		if plainString(value.Text, flow) {
			return value.Text, nil
		}
		raw, err := text16.Quote(value.Text)
		return string(raw), err
	}
	if value == nil || value.Kind == values.Null {
		if node.Value == "" {
			return "", nil
		}
		return node.Value, nil
	}
	if value.Kind == values.Boolean {
		return node.Value, nil
	}
	if value.Kind == values.Number {
		clean := strings.ReplaceAll(node.Value, "_", "")
		if strings.HasPrefix(clean, "0x") {
			return "0x" + strconv.FormatUint(uint64(value.Numeric), 16), nil
		}
		if strings.HasPrefix(clean, "0o") {
			return "0o" + strconv.FormatUint(uint64(value.Numeric), 8), nil
		}
		if d.version == "1.1" && len(clean) > 1 && clean[0] == '0' && !strings.ContainsAny(clean, ".eE") {
			return "0" + strconv.FormatUint(uint64(value.Numeric), 8), nil
		}
		if math.IsNaN(value.Numeric) {
			return ".nan", nil
		}
		if math.IsInf(value.Numeric, 1) {
			return ".inf", nil
		}
		if math.IsInf(value.Numeric, -1) {
			return "-.inf", nil
		}
		if value.Numeric == 0 && math.Signbit(value.Numeric) {
			return "-0", nil
		}
		if strings.ContainsAny(node.Value, "eE") {
			parts := strings.Split(strconv.FormatFloat(value.Numeric, 'e', -1, 64), "e")
			exponent, _ := strconv.Atoi(parts[1])
			sign := ""
			if exponent >= 0 {
				sign = "+"
			}
			return parts[0] + "e" + sign + strconv.Itoa(exponent), nil
		}
		text := text16.FiniteNumberString(value.Numeric)
		if dot := strings.IndexByte(node.Value, '.'); dot >= 0 && strings.HasSuffix(node.Value, "0") && !strings.Contains(text, "e") {
			digits := len(node.Value) - dot - 1
			if !strings.Contains(text, ".") {
				text += "."
			}
			have := len(text) - strings.IndexByte(text, '.') - 1
			if have < digits {
				text += strings.Repeat("0", digits-have)
			}
		}
		return text, nil
	}
	return "", fmt.Errorf("unsupported YAML scalar")
}
func comments(text string, indent int) string {
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "#") {
			line = "#" + line
		}
		lines[i] = strings.Repeat(" ", indent) + line
	}
	return strings.Join(lines, "\n") + "\n"
}
func inlineComment(text string) string {
	if text == "" {
		return ""
	}
	if !strings.HasPrefix(text, "#") {
		text = "#" + text
	}
	return " " + text
}
func (d *document) flow(node *nativeyaml.Node) (string, error) {
	return d.flowAt(node, 0)
}
func (d *document) flowAt(node *nativeyaml.Node, indent int) (string, error) {
	if node.Kind == nativeyaml.AliasNode {
		return "*" + node.Value, nil
	}
	parts := []string{}
	switch node.Kind {
	case nativeyaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, err := d.scalar(node.Content[i], true)
			if err != nil {
				return "", err
			}
			value, err := d.flowAt(node.Content[i+1], indent+2)
			if err != nil {
				return "", err
			}
			// A multiline flow collection is an implicit mapping value on its
			// own indented line. Shift the already-rendered child one level;
			// recursively rendering it again would multiply work at each depth.
			if strings.Contains(value, "\n") && (node.Content[i+1].Kind == nativeyaml.MappingNode || node.Content[i+1].Kind == nativeyaml.SequenceNode) {
				value = strings.ReplaceAll(value, "\n", "\n  ")
				parts = append(parts, key+":\n"+strings.Repeat(" ", indent+4)+value)
			} else {
				parts = append(parts, key+": "+value)
			}
		}
		prefix := ""
		if node.Anchor != "" {
			prefix = "&" + node.Anchor + " "
		}
		if len(parts) == 0 {
			return prefix + "{}", nil
		}
		return prefix + flowCollection("{", "}", parts, indent), nil
	case nativeyaml.SequenceNode:
		for _, item := range node.Content {
			value, err := d.flowAt(item, indent+2)
			if err != nil {
				return "", err
			}
			parts = append(parts, value)
		}
		prefix := ""
		if node.Anchor != "" {
			prefix = "&" + node.Anchor + " "
		}
		if len(parts) == 0 {
			return prefix + "[]", nil
		}
		return prefix + flowCollection("[", "]", parts, indent), nil
	default:
		text, err := d.scalar(node, true)
		if node.Anchor != "" {
			text = "&" + node.Anchor + " " + text
		}
		return text, err
	}
}
func flowCollection(start, end string, parts []string, indent int) string {
	length := 2
	newline := false
	for i, part := range parts {
		length += len(text16.Units(part)) + 2
		if i < len(parts)-1 {
			length++
		}
		newline = newline || strings.Contains(part, "\n")
	}
	if length > 80 || newline {
		return start + "\n" + strings.Repeat(" ", indent+2) + strings.Join(parts, ",\n"+strings.Repeat(" ", indent+2)) + "\n" + strings.Repeat(" ", indent) + end
	}
	return start + " " + strings.Join(parts, ", ") + " " + end
}
func (d *document) block(node *nativeyaml.Node, indent int) (string, error) {
	pad := strings.Repeat(" ", indent)
	if node.Kind == nativeyaml.AliasNode || node.Kind == nativeyaml.ScalarNode {
		text, err := d.scalar(node, false)
		return pad + text + inlineComment(node.LineComment) + "\n", err
	}
	if node.Style&nativeyaml.FlowStyle != 0 || len(node.Content) == 0 {
		text, err := d.flowAt(node, indent)
		return pad + text + inlineComment(node.LineComment) + "\n", err
	}
	var out strings.Builder
	if node.Kind == nativeyaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			out.WriteString(comments(key.HeadComment, indent))
			keyText, err := d.scalar(key, false)
			if err != nil {
				return "", err
			}
			out.WriteString(pad + keyText + ":")
			anchor := ""
			if value.Anchor != "" {
				anchor = " &" + value.Anchor
			}
			if value.Kind != nativeyaml.ScalarNode && value.Kind != nativeyaml.AliasNode && value.Style&nativeyaml.FlowStyle == 0 && len(value.Content) > 0 {
				out.WriteString(anchor + inlineComment(value.LineComment) + "\n")
				child, err := d.block(value, indent+2)
				if err != nil {
					return "", err
				}
				out.WriteString(child)
			} else if value.Kind == nativeyaml.ScalarNode && value.Style&(nativeyaml.LiteralStyle|nativeyaml.FoldedStyle) != 0 {
				indicator := "|"
				if value.Style&nativeyaml.FoldedStyle != 0 {
					indicator = ">"
				}
				if !strings.HasSuffix(value.Value, "\n") {
					indicator += "-"
				} else if strings.HasSuffix(value.Value, "\n\n") {
					indicator += "+"
				}
				out.WriteString(" " + indicator + inlineComment(value.LineComment) + "\n")
				body := strings.TrimSuffix(value.Value, "\n")
				for _, line := range strings.Split(body, "\n") {
					out.WriteString(strings.Repeat(" ", indent+2) + line + "\n")
				}
			} else {
				text, err := d.flow(value)
				if err != nil {
					return "", err
				}
				if value.Kind == nativeyaml.ScalarNode || value.Kind == nativeyaml.AliasNode {
					text, err = d.scalar(value, false)
					if err != nil {
						return "", err
					}
					if anchor != "" {
						text = strings.TrimSpace(anchor) + " " + text
					}
				}
				if text != "" {
					out.WriteString(" " + text)
				}
				out.WriteString(inlineComment(value.LineComment) + "\n")
			}
			out.WriteString(comments(key.FootComment, indent))
			out.WriteString(comments(value.FootComment, indent))
		}
	} else if node.Kind == nativeyaml.SequenceNode {
		for _, item := range node.Content {
			out.WriteString(comments(item.HeadComment, indent))
			if item.Kind == nativeyaml.MappingNode && item.Style&nativeyaml.FlowStyle == 0 && len(item.Content) > 0 {
				text, err := d.block(item, indent+2)
				if err != nil {
					return "", err
				}
				out.WriteString(pad + "- " + strings.TrimPrefix(text, strings.Repeat(" ", indent+2)))
			} else {
				text, err := d.flow(item)
				if err != nil {
					return "", err
				}
				out.WriteString(pad + "- " + text + inlineComment(item.LineComment) + "\n")
			}
			out.WriteString(comments(item.FootComment, indent))
		}
	}
	return out.String(), nil
}
func (d *document) render() (string, error) {
	root := d.contents()
	if root == nil {
		return comments(d.root.HeadComment, 0), nil
	}
	body, err := d.block(root, 0)
	if err != nil {
		return "", err
	}
	prefix := comments(d.root.HeadComment, 0) + comments(root.HeadComment, 0)
	if d.directive != "" {
		prefix = d.directive + "\n---\n" + prefix
	}
	return d.presentation(prefix + body + comments(root.FootComment, 0) + comments(d.root.FootComment, 0)), nil
}
