package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// ValueKind identifies the JSON type of a Value.
type ValueKind uint8

const (
	KindUndefined ValueKind = iota
	KindNull
	KindBoolean
	KindNumber
	KindString
	KindArray
	KindObject
)

// Member is one key/value pair inside an ordered JSON object.
type Member struct {
	Key   string
	Value Value
}

// Value is a pure-Go dynamic JSON value that preserves object member order.
type Value struct {
	Kind    ValueKind
	Bool    bool
	Num     float64
	Text    string
	Items   []Value
	Members []Member
}

// Get returns the member value for key when v is an object, or U otherwise.
func (v Value) Get(key string) Value {
	if v.Kind != KindObject {
		return U
	}
	for i := len(v.Members) - 1; i >= 0; i-- {
		if v.Members[i].Key == key {
			return v.Members[i].Value
		}
	}
	return U
}

// Set updates an existing member in place or appends a new member to an object.
func (v *Value) Set(key string, val Value) {
	if v.Kind != KindObject {
		return
	}
	for i := range v.Members {
		if v.Members[i].Key == key {
			v.Members[i].Value = val
			return
		}
	}
	v.Members = append(v.Members, Member{Key: key, Value: val})
}

// Keys returns the member keys of an object in insertion order.
func (v Value) Keys() []string {
	if v.Kind != KindObject {
		return nil
	}
	keys := make([]string, 0, len(v.Members))
	for _, m := range v.Members {
		if m.Value.Kind == KindUndefined {
			continue
		}
		keys = append(keys, m.Key)
	}
	return keys
}

// Nullish reports whether v is undefined or null.
func (v Value) Nullish() bool {
	return v.Kind == KindUndefined || v.Kind == KindNull
}

// Truthy reports whether v is present and non-zero/non-empty.
func (v Value) Truthy() bool {
	switch v.Kind {
	case KindUndefined, KindNull:
		return false
	case KindBoolean:
		return v.Bool
	case KindNumber:
		return v.Num != 0 && !math.IsNaN(v.Num)
	case KindString:
		return v.Text != ""
	case KindArray, KindObject:
		return true
	default:
		return false
	}
}

// StringValue converts a scalar Value into a string representation.
func (v Value) StringValue() string {
	switch v.Kind {
	case KindUndefined:
		return "undefined"
	case KindNull:
		return "null"
	case KindBoolean:
		if v.Bool {
			return "true"
		}
		return "false"
	case KindNumber:
		return FormatNumber(v.Num)
	case KindString:
		return v.Text
	default:
		return ""
	}
}

// NumberValue converts a scalar Value into a float64, returning NaN when non-numeric.
func (v Value) NumberValue() float64 {
	switch v.Kind {
	case KindNumber:
		return v.Num
	case KindBoolean:
		if v.Bool {
			return 1
		}
		return 0
	case KindNull:
		return 0
	case KindString:
		s := strings.TrimSpace(v.Text)
		if s == "" {
			return 0
		}
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return math.NaN()
		}
		return n
	default:
		return math.NaN()
	}
}

// FormatNumber formats a float64 using standard Go JSON number formatting.
func FormatNumber(n float64) string {
	if math.IsNaN(n) {
		return "NaN"
	}
	if math.IsInf(n, 1) {
		return "Infinity"
	}
	if math.IsInf(n, -1) {
		return "-Infinity"
	}
	if n == 0 {
		return "0"
	}
	b, err := json.Marshal(n)
	if err != nil {
		return strconv.FormatFloat(n, 'g', -1, 64)
	}
	return string(b)
}

// Parse decodes a single JSON document into an ordered Value using encoding/json.
func Parse(raw []byte) (Value, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	v, err := decodeValue(dec)
	if err != nil {
		return U, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return U, errors.New("unexpected trailing JSON data")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (Value, error) {
	tok, err := dec.Token()
	if err != nil {
		return U, err
	}
	switch t := tok.(type) {
	case nil:
		return Null, nil
	case bool:
		return B(t), nil
	case float64:
		return N(t), nil
	case string:
		return S(t), nil
	case json.Delim:
		switch t {
		case '[':
			items := make([]Value, 0)
			for dec.More() {
				item, err := decodeValue(dec)
				if err != nil {
					return U, err
				}
				items = append(items, item)
			}
			end, err := dec.Token()
			if err != nil {
				return U, err
			}
			if end != json.Delim(']') {
				return U, errors.New("expected closing ']'")
			}
			return Value{Kind: KindArray, Items: items}, nil
		case '{':
			obj := Value{Kind: KindObject, Members: make([]Member, 0)}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return U, err
				}
				key, ok := keyTok.(string)
				if !ok {
					return U, errors.New("expected object key string")
				}
				val, err := decodeValue(dec)
				if err != nil {
					return U, err
				}
				obj.Set(key, val)
			}
			end, err := dec.Token()
			if err != nil {
				return U, err
			}
			if end != json.Delim('}') {
				return U, errors.New("expected closing '}'")
			}
			return obj, nil
		default:
			return U, fmt.Errorf("unexpected JSON delimiter %v", t)
		}
	default:
		return U, fmt.Errorf("unexpected JSON token %T", tok)
	}
}

// Stringify encodes v as JSON with optional space indentation (clamped to 0..10).
// HTML characters (<, >, &) are preserved unescaped; undefined object members are omitted.
func Stringify(v Value, indent int) ([]byte, error) {
	if indent < 0 {
		indent = 0
	}
	if indent > 10 {
		indent = 10
	}
	var out bytes.Buffer
	if err := encodeValue(&out, v, indent, 0); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func writeJSONString(out *bytes.Buffer, s string) error {
	var tmp bytes.Buffer
	enc := json.NewEncoder(&tmp)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return err
	}
	b := tmp.Bytes()
	if len(b) > 0 && b[len(b)-1] == '\n' {
		b = b[:len(b)-1]
	}
	out.Write(b)
	return nil
}

func encodeValue(out *bytes.Buffer, v Value, indent, depth int) error {
	switch v.Kind {
	case KindUndefined:
		return errors.New("cannot stringify undefined root")
	case KindNull:
		out.WriteString("null")
	case KindBoolean:
		if v.Bool {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
	case KindNumber:
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			out.WriteString("null")
		} else {
			out.WriteString(FormatNumber(v.Num))
		}
	case KindString:
		return writeJSONString(out, v.Text)
	case KindArray:
		out.WriteByte('[')
		for i, item := range v.Items {
			if item.Kind == KindUndefined {
				item = Null
			}
			if i > 0 {
				out.WriteByte(',')
			}
			if indent > 0 {
				out.WriteByte('\n')
				out.WriteString(strings.Repeat(" ", indent*(depth+1)))
			}
			if err := encodeValue(out, item, indent, depth+1); err != nil {
				return err
			}
		}
		if len(v.Items) > 0 && indent > 0 {
			out.WriteByte('\n')
			out.WriteString(strings.Repeat(" ", indent*depth))
		}
		out.WriteByte(']')
	case KindObject:
		out.WriteByte('{')
		count := 0
		for _, m := range v.Members {
			if m.Value.Kind == KindUndefined {
				continue
			}
			if count > 0 {
				out.WriteByte(',')
			}
			if indent > 0 {
				out.WriteByte('\n')
				out.WriteString(strings.Repeat(" ", indent*(depth+1)))
			}
			if err := writeJSONString(out, m.Key); err != nil {
				return err
			}
			out.WriteByte(':')
			if indent > 0 {
				out.WriteByte(' ')
			}
			if err := encodeValue(out, m.Value, indent, depth+1); err != nil {
				return err
			}
			count++
		}
		if count > 0 && indent > 0 {
			out.WriteByte('\n')
			out.WriteString(strings.Repeat(" ", indent*depth))
		}
		out.WriteByte('}')
	default:
		return fmt.Errorf("unsupported value kind %d", v.Kind)
	}
	return nil
}
