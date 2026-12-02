package plan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

type Kind uint8

const (
	Missing Kind = iota
	NullKind
	BoolKind
	NumberKind
	StringKind
	ArrayKind
	ObjectKind
)

type Member struct {
	Key   string
	Value Value
}

// Value is a lightweight, insertion-order-preserving JSON value built on stdlib encoding/json.
type Value struct {
	Kind    Kind
	Bool    bool
	Num     float64
	Text    string
	Items   []Value
	Members []Member
}

func Null() Value                      { return Value{Kind: NullKind} }
func Str(s string) Value               { return Value{Kind: StringKind, Text: s} }
func Num(n float64) Value              { return Value{Kind: NumberKind, Num: n} }
func Bool(b bool) Value                { return Value{Kind: BoolKind, Bool: b} }
func Arr(items ...Value) Value         { return Value{Kind: ArrayKind, Items: items} }
func Field(key string, v Value) Member { return Member{Key: key, Value: v} }

func Obj(members ...Member) Value {
	v := Value{Kind: ObjectKind}
	for _, m := range members {
		v.Set(m.Key, m.Value)
	}
	return v
}

func First(values ...Value) Value {
	for _, v := range values {
		if v.Truthy() {
			return v
		}
	}
	if len(values) > 0 {
		return values[len(values)-1]
	}
	return Value{}
}

func (v Value) Get(key string) Value {
	if v.Kind == ObjectKind {
		for _, m := range v.Members {
			if m.Key == key {
				return m.Value
			}
		}
	}
	return Value{}
}

func (v *Value) Set(key string, value Value) {
	v.Kind = ObjectKind
	v.Members = append([]Member(nil), v.Members...)
	for i := range v.Members {
		if v.Members[i].Key == key {
			v.Members[i].Value = value
			return
		}
	}
	v.Members = append(v.Members, Member{Key: key, Value: value})
}

func (v *Value) Delete(key string) bool {
	if v.Kind != ObjectKind {
		return false
	}
	for i := range v.Members {
		if v.Members[i].Key == key {
			next := make([]Member, 0, len(v.Members)-1)
			next = append(next, v.Members[:i]...)
			next = append(next, v.Members[i+1:]...)
			v.Members = next
			return true
		}
	}
	return false
}

func (v Value) Keys() []string {
	if v.Kind != ObjectKind {
		return []string{}
	}
	keys := make([]string, len(v.Members))
	for i, m := range v.Members {
		keys[i] = m.Key
	}
	return keys
}

func (v Value) Nullish() bool { return v.Kind == Missing || v.Kind == NullKind }

func (v Value) Truthy() bool {
	switch v.Kind {
	case Missing, NullKind:
		return false
	case BoolKind:
		return v.Bool
	case NumberKind:
		return v.Num != 0 && !math.IsNaN(v.Num)
	case StringKind:
		return v.Text != ""
	default:
		return true
	}
}

func formatNumber(n float64) string {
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
	if math.Trunc(n) == n && math.Abs(n) < 1e15 {
		return strconv.FormatInt(int64(n), 10)
	}
	return strconv.FormatFloat(n, 'g', -1, 64)
}

func (v Value) String() string {
	switch v.Kind {
	case Missing:
		return ""
	case NullKind:
		return "null"
	case BoolKind:
		return strconv.FormatBool(v.Bool)
	case NumberKind:
		return formatNumber(v.Num)
	case StringKind:
		return v.Text
	case ArrayKind:
		parts := make([]string, len(v.Items))
		for i, item := range v.Items {
			if !item.Nullish() {
				parts[i] = item.String()
			}
		}
		return strings.Join(parts, ",")
	case ObjectKind:
		raw, err := Stringify(v, 0)
		if err != nil {
			return "{}"
		}
		return string(raw)
	default:
		return ""
	}
}

func (v Value) Number() float64 {
	switch v.Kind {
	case Missing:
		return math.NaN()
	case NullKind:
		return 0
	case NumberKind:
		return v.Num
	case BoolKind:
		if v.Bool {
			return 1
		}
		return 0
	case StringKind:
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

func (v Value) RawJSON() ([]byte, error)     { return Stringify(v, 0) }
func (v Value) MarshalJSON() ([]byte, error) { return Stringify(v, 0) }
func (v *Value) UnmarshalJSON(data []byte) error {
	parsed, err := Parse(data)
	if err != nil {
		return err
	}
	*v = parsed
	return nil
}

func Parse(raw []byte) (Value, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	v, err := decodeToken(dec)
	if err != nil {
		return Value{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return Value{}, fmt.Errorf("unexpected trailing JSON token")
	}
	return v, nil
}

func decodeToken(dec *json.Decoder) (Value, error) {
	tok, err := dec.Token()
	if err != nil {
		return Value{}, err
	}
	return decodeFrom(dec, tok)
}

func decodeFrom(dec *json.Decoder, tok json.Token) (Value, error) {
	switch x := tok.(type) {
	case nil:
		return Null(), nil
	case bool:
		return Bool(x), nil
	case float64:
		return Num(x), nil
	case string:
		return Str(x), nil
	case json.Delim:
		switch x {
		case '[':
			items := []Value{}
			for dec.More() {
				item, err := decodeToken(dec)
				if err != nil {
					return Value{}, err
				}
				items = append(items, item)
			}
			if _, err := dec.Token(); err != nil {
				return Value{}, err
			}
			return Value{Kind: ArrayKind, Items: items}, nil
		case '{':
			obj := Value{Kind: ObjectKind}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return Value{}, err
				}
				key, ok := keyTok.(string)
				if !ok {
					return Value{}, fmt.Errorf("expected object key string")
				}
				val, err := decodeToken(dec)
				if err != nil {
					return Value{}, err
				}
				obj.Set(key, val)
			}
			if _, err := dec.Token(); err != nil {
				return Value{}, err
			}
			return obj, nil
		}
	}
	return Value{}, fmt.Errorf("unexpected JSON token %v", tok)
}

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

func encodeString(out *bytes.Buffer, s string) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return err
	}
	out.Write(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
	return nil
}

func writeIndent(out *bytes.Buffer, indent, depth int) {
	if indent > 0 {
		out.WriteByte('\n')
		out.WriteString(strings.Repeat(" ", indent*depth))
	}
}

func encodeValue(out *bytes.Buffer, v Value, indent, depth int) error {
	switch v.Kind {
	case Missing:
		return fmt.Errorf("cannot encode missing JSON root")
	case NullKind:
		out.WriteString("null")
	case BoolKind:
		out.WriteString(strconv.FormatBool(v.Bool))
	case NumberKind:
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			out.WriteString("null")
		} else {
			out.WriteString(formatNumber(v.Num))
		}
	case StringKind:
		return encodeString(out, v.Text)
	case ArrayKind:
		if len(v.Items) == 0 {
			out.WriteString("[]")
			return nil
		}
		out.WriteByte('[')
		for i, item := range v.Items {
			if i > 0 {
				out.WriteByte(',')
			}
			writeIndent(out, indent, depth+1)
			if item.Kind == Missing {
				out.WriteString("null")
			} else if err := encodeValue(out, item, indent, depth+1); err != nil {
				return err
			}
		}
		writeIndent(out, indent, depth)
		out.WriteByte(']')
	case ObjectKind:
		visible := make([]Member, 0, len(v.Members))
		for _, m := range v.Members {
			if m.Value.Kind != Missing {
				visible = append(visible, m)
			}
		}
		if len(visible) == 0 {
			out.WriteString("{}")
			return nil
		}
		out.WriteByte('{')
		for i, m := range visible {
			if i > 0 {
				out.WriteByte(',')
			}
			writeIndent(out, indent, depth+1)
			if err := encodeString(out, m.Key); err != nil {
				return err
			}
			out.WriteByte(':')
			if indent > 0 {
				out.WriteByte(' ')
			}
			if err := encodeValue(out, m.Value, indent, depth+1); err != nil {
				return err
			}
		}
		writeIndent(out, indent, depth)
		out.WriteByte('}')
	}
	return nil
}
