// Package jsonorder owns ordered value mechanics, not the JSON grammar or codecs.
package jsonorder

import (
	"sort"
	"strconv"
)

type Undefined struct{}
type BigInt string

func (BigInt) MarshalJSON() ([]byte, error) {
	return nil, &Error{Name: "TypeError", Message: "Do not know how to serialize a BigInt"}
}

type Date struct{ Milliseconds float64 }
type Field struct {
	Key   string
	Value any
}
type Object struct {
	Fields []Field
	codecs Codecs
}

func (o *Object) WithCodecs(codecs Codecs) *Object { o.codecs = codecs; return o }
func (o *Object) MarshalJSON() ([]byte, error) {
	if o == nil {
		return []byte("null"), nil
	}
	if o.codecs.Quote == nil {
		return nil, &Error{Name: "TypeError", Message: "ordered object requires text16 codecs"}
	}
	data, _, err := Stringify(o, o.codecs)
	return data, err
}

type Map struct{ Entries [][2]any }
type Set struct{ Values []any }
type Vector struct {
	Kind  string
	Bytes []byte
}
type Handle struct{ ID, Kind string }

type Error struct {
	Name, Message string
	Own           *Object
}

func (e *Error) Error() string  { return e.Message }
func (e *Error) JSName() string { return e.Name }

func New(fields ...Field) *Object {
	o := &Object{Fields: []Field{}}
	for _, field := range fields {
		o.Set(field.Key, field.Value)
	}
	return o
}
func (o *Object) Set(key string, value any) {
	for i := range o.Fields {
		if o.Fields[i].Key == key {
			o.Fields[i].Value = value
			return
		}
	}
	o.Fields = append(o.Fields, Field{key, value})
}
func (o *Object) Get(key string) (any, bool) {
	if o != nil {
		for _, field := range o.Fields {
			if field.Key == key {
				return field.Value, true
			}
		}
	}
	return Undefined{}, false
}
func (o *Object) Delete(key string) {
	for i, field := range o.Fields {
		if field.Key == key {
			o.Fields = append(o.Fields[:i], o.Fields[i+1:]...)
			return
		}
	}
}
func index(key string) (uint64, bool) {
	n, err := strconv.ParseUint(key, 10, 32)
	return n, err == nil && n < 4294967295 && strconv.FormatUint(n, 10) == key
}

// Enumeration sorts array-index keys only; other properties retain insertion order.
func (o *Object) Entries() []Field {
	if o == nil {
		return nil
	}
	indices, other := []Field{}, []Field{}
	for _, field := range o.Fields {
		if _, ok := index(field.Key); ok {
			indices = append(indices, field)
		} else {
			other = append(other, field)
		}
	}
	sort.Slice(indices, func(i, j int) bool { a, _ := index(indices[i].Key); b, _ := index(indices[j].Key); return a < b })
	return append(indices, other...)
}
func (o *Object) Keys() []string {
	out := []string{}
	for _, field := range o.Entries() {
		out = append(out, field.Key)
	}
	return out
}
func Clone(v any) any {
	switch x := v.(type) {
	case *Object:
		if x == nil {
			return (*Object)(nil)
		}
		o := New().WithCodecs(x.codecs)
		for _, f := range x.Fields {
			o.Set(f.Key, Clone(f.Value))
		}
		return o
	case []any:
		out := make([]any, len(x))
		for i, v := range x {
			out[i] = Clone(v)
		}
		return out
	case Map:
		out := Map{}
		for _, entry := range x.Entries {
			out.Entries = append(out.Entries, [2]any{Clone(entry[0]), Clone(entry[1])})
		}
		return out
	case Set:
		out := Set{}
		for _, v := range x.Values {
			out.Values = append(out.Values, Clone(v))
		}
		return out
	case Vector:
		return Vector{x.Kind, append([]byte(nil), x.Bytes...)}
	default:
		return v
	}
}
