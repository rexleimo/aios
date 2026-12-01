package values

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	contextvalue "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Parse keeps source member order, duplicate-member final values, and isolated
// UTF-16 units. The standard grammar validator runs before the span walk.
func Parse(raw []byte) (*Value, error) {
	if !json.Valid(raw) {
		var invalid any
		err := json.Unmarshal(raw, &invalid)
		return nil, &Fault{Name: "SyntaxError", Message: contextvalue.JSONError(raw, err)}
	}
	p := parser{raw: raw}
	result, err := p.value()
	return result, err
}

type parser struct {
	raw []byte
	at  int
}

func (p *parser) space() {
	for p.at < len(p.raw) && strings.ContainsRune(" \r\n\t", rune(p.raw[p.at])) {
		p.at++
	}
}
func (p *parser) quoted() (string, error) {
	start := p.at
	p.at++
	for p.at < len(p.raw) {
		if p.raw[p.at] == '\\' {
			p.at += 2
			continue
		}
		if p.raw[p.at] == '"' {
			p.at++
			break
		}
		p.at++
	}
	var text string
	err := text16.Unmarshal(p.raw[start:p.at], &text)
	return text, err
}
func (p *parser) value() (*Value, error) {
	p.space()
	if p.at >= len(p.raw) {
		return nil, fmt.Errorf("empty JSON value")
	}
	switch p.raw[p.at] {
	case '"':
		text, err := p.quoted()
		return NewString(text), err
	case '{':
		result := NewObject()
		p.at++
		p.space()
		for p.raw[p.at] != '}' {
			key, err := p.quoted()
			if err != nil {
				return nil, err
			}
			p.space()
			p.at++
			value, err := p.value()
			if err != nil {
				return nil, err
			}
			result.Set(key, value)
			p.space()
			if p.raw[p.at] != ',' {
				break
			}
			p.at++
			p.space()
		}
		p.at++
		return result, nil
	case '[':
		result := NewArray()
		p.at++
		p.space()
		for p.raw[p.at] != ']' {
			value, err := p.value()
			if err != nil {
				return nil, err
			}
			result.Items = append(result.Items, value)
			p.space()
			if p.raw[p.at] != ',' {
				break
			}
			p.at++
			p.space()
		}
		p.at++
		return result, nil
	default:
		start := p.at
		for p.at < len(p.raw) && !strings.ContainsRune(",}] \t\r\n", rune(p.raw[p.at])) {
			p.at++
		}
		text := string(p.raw[start:p.at])
		switch text {
		case "null":
			return &Value{Kind: Null}, nil
		case "true":
			return NewBool(true), nil
		case "false":
			return NewBool(false), nil
		}
		return NewNumber(text16.ParseNumber(text)), nil
	}
}

func (v *Value) MarshalJSON() ([]byte, error) { return v.Encode("", false) }
func (v *Value) UnmarshalJSON(raw []byte) error {
	parsed, err := Parse(raw)
	if err != nil {
		return err
	}
	*v = *parsed
	return nil
}
func (v *Value) Encode(indent string, canonical bool) ([]byte, error) {
	var out bytes.Buffer
	if err := encode(&out, v, indent, "", canonical, nil, nil, ""); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
func encode(out *bytes.Buffer, value *Value, indent, prefix string, canonical bool, ancestors []*Value, edges []string, edge string) error {
	if value == nil || value.Kind == Undefined || value.Kind == Null {
		out.WriteString("null")
		return nil
	}
	switch value.Kind {
	case Boolean:
		if value.Bool {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
	case Number:
		if math.IsNaN(value.Numeric) || math.IsInf(value.Numeric, 0) {
			out.WriteString("null")
		} else {
			out.WriteString(text16.FiniteNumberString(value.Numeric))
		}
	case String:
		raw, err := text16.Quote(value.Text)
		if err != nil {
			return err
		}
		out.Write(raw)
	case Array, Object:
		for i, previous := range ancestors {
			if previous == value {
				return circular(value, ancestors[i+1:], append(edges[i+1:], edge))
			}
		}
		ancestors = append(ancestors, value)
		edges = append(edges, edge)
		isObject := value.Kind == Object
		open, close := byte('['), byte(']')
		if isObject {
			open, close = '{', '}'
		}
		out.WriteByte(open)
		keys := value.Keys()
		if canonical {
			sort.SliceStable(keys, func(i, j int) bool { return compareUnits(keys[i], keys[j]) < 0 })
			ordered := NewObject()
			for _, key := range keys {
				ordered.Set(key, value.Get(key))
			}
			keys = ordered.Keys()
		}
		count := len(value.Items)
		if isObject {
			count = len(keys)
		}
		written := 0
		for i := 0; i < count; i++ {
			var item *Value
			if isObject {
				item = value.Get(keys[i])
				if item == nil || item.Kind == Undefined {
					continue
				}
			} else {
				item = value.Items[i]
			}
			if written > 0 {
				out.WriteByte(',')
			}
			if indent != "" {
				out.WriteByte('\n')
				out.WriteString(prefix + indent)
			}
			if isObject {
				quoted, err := text16.Quote(keys[i])
				if err != nil {
					return err
				}
				out.Write(quoted)
				out.WriteByte(':')
				if indent != "" {
					out.WriteByte(' ')
				}
			}
			label := fmt.Sprintf("index %d", i)
			if isObject {
				label = "property '" + keys[i] + "'"
			}
			if err := encode(out, item, indent, prefix+indent, canonical, ancestors, edges, label); err != nil {
				return err
			}
			written++
		}
		if written > 0 && indent != "" {
			out.WriteByte('\n')
			out.WriteString(prefix)
		}
		out.WriteByte(close)
	default:
		return fmt.Errorf("unsupported JSON value kind %d", value.Kind)
	}
	return nil
}
func circular(value *Value, ancestors []*Value, edges []string) error {
	constructor := func(v *Value) string {
		if v.Kind == Array {
			return "Array"
		}
		return "Object"
	}
	message := "Converting circular structure to JSON\n    --> starting at object with constructor '" + constructor(value) + "'"
	for i, parent := range ancestors {
		message += "\n    |     " + edges[i] + " -> object with constructor '" + constructor(parent) + "'"
	}
	message += "\n    --- " + edges[len(edges)-1] + " closes the circle"
	return &Fault{Name: "TypeError", Message: message}
}
func compareUnits(a, b string) int {
	left, right := text16.Units(a), text16.Units(b)
	for i := 0; i < len(left) && i < len(right); i++ {
		if left[i] < right[i] {
			return -1
		}
		if left[i] > right[i] {
			return 1
		}
	}
	if len(left) < len(right) {
		return -1
	}
	if len(left) > len(right) {
		return 1
	}
	return 0
}
