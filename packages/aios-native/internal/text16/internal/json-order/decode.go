package jsonorder

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Decode consumes standard-decoder tokens. The text16 facade validates and masks
// isolated surrogate strings before entering, then restores tokens through unmask.
func Decode(data []byte, unmask func(string) string, codecs Codecs) (any, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var parse func() (any, error)
	parse = func() (any, error) {
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := token.(type) {
		case json.Delim:
			if t == '{' {
				o := New().WithCodecs(codecs)
				for d.More() {
					key, err := d.Token()
					if err != nil {
						return nil, err
					}
					value, err := parse()
					if err != nil {
						return nil, err
					}
					o.Set(unmask(key.(string)), value)
				}
				_, err = d.Token()
				return o, err
			}
			if t == '[' {
				out := []any{}
				for d.More() {
					v, err := parse()
					if err != nil {
						return nil, err
					}
					out = append(out, v)
				}
				_, err = d.Token()
				return out, err
			}
			return nil, fmt.Errorf("unexpected JSON delimiter %q", t)
		case string:
			return unmask(t), nil
		case json.Number:
			n, _ := t.Float64()
			return n, nil // JSON.parse permits numeric overflow to Infinity.
		default:
			return token, nil
		}
	}
	return parse()
}
