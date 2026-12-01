package jsonvalue

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Parse validates JSON grammar, then retains member insertion order, duplicate
// last values at their first positions, UTF-16 strings and original wire tokens.
func Parse(data []byte) (Value, error) {
	if !json.Valid(data) {
		return Value{}, fmt.Errorf("invalid JSON")
	}
	p := parser{data: data}
	return p.value()
}

type parser struct {
	data []byte
	pos  int
}

func (p *parser) space() {
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			break
		}
		p.pos++
	}
}
func (p *parser) string() (string, error) {
	start := p.pos
	p.pos++
	for p.data[p.pos] != '"' {
		if p.data[p.pos] == '\\' {
			p.pos++
		}
		p.pos++
	}
	p.pos++
	v, e := text16.Decode(p.data[start:p.pos])
	if e != nil {
		return "", e
	}
	return v.(string), nil
}
func (p *parser) value() (Value, error) {
	p.space()
	start := p.pos
	v := Value{}
	switch p.data[p.pos] {
	case '{':
		v = Obj()
		p.pos++
		p.space()
		for p.data[p.pos] != '}' {
			key, e := p.string()
			if e != nil {
				return v, e
			}
			p.space()
			p.pos++
			x, e := p.value()
			if e != nil {
				return v, e
			}
			v.Set(key, x)
			p.space()
			if p.data[p.pos] != ',' {
				break
			}
			p.pos++
			p.space()
		}
		p.pos++
	case '[':
		v = Arr()
		p.pos++
		p.space()
		for p.data[p.pos] != ']' {
			x, e := p.value()
			if e != nil {
				return v, e
			}
			v.Items = append(v.Items, x)
			p.space()
			if p.data[p.pos] != ',' {
				break
			}
			p.pos++
			p.space()
		}
		p.pos++
	case '"':
		s, e := p.string()
		if e != nil {
			return v, e
		}
		v = Str(s)
	case 't':
		v = Bool(true)
		p.pos += 4
	case 'f':
		v = Bool(false)
		p.pos += 5
	case 'n':
		v = Value{Kind: Null}
		p.pos += 4
	default:
		for p.pos < len(p.data) {
			c := p.data[p.pos]
			if !(c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.' || c == 'e' || c == 'E') {
				break
			}
			p.pos++
		}
		n, _ := strconv.ParseFloat(string(p.data[start:p.pos]), 64)
		v = Num(n)
	}
	v.raw = append([]byte(nil), p.data[start:p.pos]...)
	return v, nil
}
