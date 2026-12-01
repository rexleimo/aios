// Package catalog reads canonical static source declarations without executing JavaScript.
package catalog

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type token struct {
	text   string
	quoted bool
}
type decoder struct {
	tokens []token
	at     int
}

func Declaration(file, name string) (*v.Value, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	tokens, err := lex(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	for i := 0; i+2 < len(tokens); i++ {
		if tokens[i].text == "const" && tokens[i+1].text == name && tokens[i+2].text == "=" {
			d := decoder{tokens: tokens, at: i + 3}
			value, err := d.value()
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", file, name, err)
			}
			return value, nil
		}
	}
	return nil, fmt.Errorf("missing canonical declaration %s in %s", name, file)
}

func lex(text string) ([]token, error) {
	result := []token{}
	for i := 0; i < len(text); {
		if unicode.IsSpace(rune(text[i])) {
			i++
			continue
		}
		if strings.HasPrefix(text[i:], "//") {
			end := strings.IndexByte(text[i:], '\n')
			if end < 0 {
				break
			}
			i += end + 1
			continue
		}
		if strings.HasPrefix(text[i:], "/*") {
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("unclosed declaration comment")
			}
			i += end + 4
			continue
		}
		if text[i] == '\'' || text[i] == '"' || text[i] == '`' {
			quote, start := text[i], i
			i++
			var b strings.Builder
			for i < len(text) && text[i] != quote {
				if text[i] == '\\' {
					r, _, tail, err := strconv.UnquoteChar(text[i:], quote)
					if err != nil {
						return nil, fmt.Errorf("invalid static source escape at %d", i)
					}
					b.WriteRune(r)
					i = len(text) - len(tail)
				} else {
					b.WriteByte(text[i])
					i++
				}
			}
			if i >= len(text) {
				return nil, fmt.Errorf("unclosed source string at %d", start)
			}
			i++
			result = append(result, token{text: b.String(), quoted: true})
			continue
		}
		if strings.ContainsRune("{}[]():,.=;", rune(text[i])) {
			result = append(result, token{text: text[i : i+1]})
			i++
			continue
		}
		start := i
		for i < len(text) && !unicode.IsSpace(rune(text[i])) && !strings.ContainsRune("{}[]():,.=;'\"`", rune(text[i])) {
			i++
		}
		if i == start {
			return nil, fmt.Errorf("unsupported source token at %d", i)
		}
		result = append(result, token{text: text[start:i]})
	}
	return result, nil
}

func (d *decoder) take(want string) bool {
	if d.at < len(d.tokens) && d.tokens[d.at].text == want && !d.tokens[d.at].quoted {
		d.at++
		return true
	}
	return false
}
func (d *decoder) require(want string) error {
	if !d.take(want) {
		return fmt.Errorf("expected %s in static declaration", want)
	}
	return nil
}
func (d *decoder) value() (*v.Value, error) {
	if d.at >= len(d.tokens) {
		return nil, fmt.Errorf("incomplete declaration")
	}
	t := d.tokens[d.at]
	if t.quoted {
		d.at++
		return v.NewString(t.text), nil
	}
	if d.take("Object") {
		if err := d.require("."); err != nil {
			return nil, err
		}
		if err := d.require("freeze"); err != nil {
			return nil, err
		}
		if err := d.require("("); err != nil {
			return nil, err
		}
		value, err := d.value()
		if err != nil {
			return nil, err
		}
		if err = d.require(")"); err != nil {
			return nil, err
		}
		return value, nil
	}
	if d.take("{") {
		out := v.NewObject()
		for !d.take("}") {
			if d.at >= len(d.tokens) {
				return nil, fmt.Errorf("unclosed object")
			}
			key := d.tokens[d.at].text
			d.at++
			if err := d.require(":"); err != nil {
				return nil, err
			}
			value, err := d.value()
			if err != nil {
				return nil, err
			}
			out.Set(key, value)
			if !d.take(",") {
				if err = d.require("}"); err != nil {
					return nil, err
				}
				break
			}
		}
		return out, nil
	}
	if d.take("[") {
		out := v.NewArray()
		for !d.take("]") {
			value, err := d.value()
			if err != nil {
				return nil, err
			}
			out.Items = append(out.Items, value)
			if !d.take(",") {
				if err = d.require("]"); err != nil {
					return nil, err
				}
				break
			}
		}
		return out, nil
	}
	d.at++
	switch t.text {
	case "true":
		return v.NewBool(true), nil
	case "false":
		return v.NewBool(false), nil
	case "null":
		return &v.Value{Kind: v.Null}, nil
	}
	if n, err := strconv.ParseFloat(t.text, 64); err == nil {
		return v.NewNumber(n), nil
	}
	return nil, fmt.Errorf("non-static source value %s", t.text)
}
