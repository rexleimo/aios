// Package resource reads the pinned ICU text format for offline generation.
// It has no dependency on the runtime or its generated embedded outputs.
package resource

import (
	"fmt"
	"strconv"
	"strings"
	"text/scanner"
)

// Node retains resource types so a valid-looking value cannot bypass the schema.
type Node struct {
	Name, Type string
	Children   []Node
	Strings    []string
	Ints       []int64
}

type reader struct {
	s   scanner.Scanner
	t   rune
	err error
}

// Decode parses one complete resource, rejecting scanner errors and trailing data.
func Decode(raw []byte) (Node, error) {
	p := &reader{}
	p.s.Init(strings.NewReader(string(raw)))
	p.s.Mode = scanner.ScanIdents | scanner.ScanInts | scanner.ScanStrings | scanner.ScanComments | scanner.SkipComments
	p.s.Error = func(s *scanner.Scanner, message string) { p.err = fmt.Errorf("ICU text %s: %s", s.Position, message) }
	p.next()
	n := p.node(0)
	if p.t != scanner.EOF && p.err == nil {
		p.err = fmt.Errorf("ICU text: trailing data")
	}
	return n, p.err
}

func (p *reader) next() { p.t = p.s.Scan() }
func (p *reader) expect(t rune) {
	if p.err != nil {
		return
	}
	if p.t != t {
		p.err = fmt.Errorf("ICU text %s: expected %q, got %q", p.s.Position, t, p.s.TokenText())
		return
	}
	p.next()
}
func (p *reader) node(depth int) Node {
	n := Node{}
	if depth > 8 {
		p.err = fmt.Errorf("ICU text: excessive nesting")
		return n
	}
	if p.t == scanner.Ident {
		n.Name = p.s.TokenText()
		p.next()
	}
	if p.t == ':' {
		p.next()
		if p.t != scanner.Ident {
			p.err = fmt.Errorf("ICU text: missing resource type")
			return n
		}
		n.Type = p.s.TokenText()
		p.next()
		if p.t == '(' {
			p.next()
			if depth != 0 || n.Type != "table" || p.s.TokenText() != "nofallback" {
				p.err = fmt.Errorf("ICU text: invalid table modifier")
				return n
			}
			n.Type += "(nofallback)"
			p.next()
			p.expect(')')
		}
	}
	p.expect('{')
	for p.err == nil && p.t != '}' {
		switch p.t {
		case scanner.String:
			value, err := strconv.Unquote(p.s.TokenText())
			if err != nil {
				p.err = err
				break
			}
			n.Strings = append(n.Strings, value)
			p.next()
		case scanner.Int, '-':
			sign := int64(1)
			if p.t == '-' {
				sign = -1
				p.next()
			}
			if p.t != scanner.Int {
				p.err = fmt.Errorf("ICU text: missing integer")
				break
			}
			value, err := strconv.ParseInt(p.s.TokenText(), 10, 64)
			if err != nil {
				p.err = err
				break
			}
			n.Ints = append(n.Ints, sign*value)
			p.next()
		case scanner.Ident, ':':
			n.Children = append(n.Children, p.node(depth+1))
		default:
			p.err = fmt.Errorf("ICU text %s: unexpected %q", p.s.Position, p.s.TokenText())
		}
		if p.t == ',' {
			p.next()
		}
	}
	p.expect('}')
	return n
}

func fields(n Node, allowed map[string]string) (map[string]Node, error) {
	if len(n.Strings)+len(n.Ints) != 0 {
		return nil, fmt.Errorf("%s: unexpected scalar", n.Name)
	}
	out := make(map[string]Node)
	for _, child := range n.Children {
		typeName, known := allowed[child.Name]
		if !known || child.Type != typeName {
			return nil, fmt.Errorf("%s: unknown field/type %s:%s", n.Name, child.Name, child.Type)
		}
		if _, duplicate := out[child.Name]; duplicate {
			return nil, fmt.Errorf("%s: duplicate field %s", n.Name, child.Name)
		}
		out[child.Name] = child
	}
	return out, nil
}

func ints(n Node) ([]int64, error) {
	if len(n.Children)+len(n.Strings) != 0 {
		return nil, fmt.Errorf("%s: expected integers", n.Name)
	}
	return n.Ints, nil
}
func stringsOf(n Node) ([]string, error) {
	if len(n.Children)+len(n.Ints) != 0 {
		return nil, fmt.Errorf("%s: expected strings", n.Name)
	}
	return n.Strings, nil
}
