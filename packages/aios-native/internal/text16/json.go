package text16

import (
	"bytes"
	"encoding"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	jsonorder "github.com/rexleimo/aios/packages/aios-native/internal/text16/internal/json-order"
)

type Object = jsonorder.Object
type Field = jsonorder.Field
type Undefined = jsonorder.Undefined
type BigInt = jsonorder.BigInt
type Date = jsonorder.Date
type JSMap = jsonorder.Map
type JSSet = jsonorder.Set
type Vector = jsonorder.Vector
type Handle = jsonorder.Handle
type ValueError = jsonorder.Error

func Ordered(fields ...Field) *Object {
	return jsonorder.New(fields...).WithCodecs(jsonorder.Codecs{Quote: Quote, Number: FiniteNumberString})
}
func CloneOrdered(value any) any { return jsonorder.Clone(value) }
func DecodeOrdered(data []byte) (any, error) {
	if !json.Valid(data) {
		var invalid any
		return nil, json.Unmarshal(data, &invalid)
	}
	s := newSubstitutions(data)
	masked, err := stringsIn(data, func(text string) ([]byte, error) {
		if !validUTF8(text) {
			return json.Marshal(s.mask(text))
		}
		return Quote(text)
	})
	if err != nil {
		return nil, err
	}
	return jsonorder.Decode(masked, func(text string) string {
		if original, ok := s.values[text]; ok {
			return original
		}
		return text
	}, jsonorder.Codecs{Quote: Quote, Number: FiniteNumberString})
}
func Stringify(value any) ([]byte, error) {
	data, _, err := jsonorder.Stringify(value, jsonorder.Codecs{Quote: Quote, Number: FiniteNumberString})
	return data, err
}
func JSString(value any) string  { return jsonorder.String(value, FiniteNumberString) }
func JSTruthy(value any) bool    { return jsonorder.Truthy(value) }
func JSNumber(value any) float64 { return jsonorder.Number(value, FiniteNumberString, ParseNumber) }
func Nullish(value any) bool {
	if value == nil {
		return true
	}
	_, ok := value.(Undefined)
	return ok
}
func Text(value any) string {
	if Nullish(value) {
		return ""
	}
	return TrimSpace(JSString(value))
}

// stringsIn walks JSON string tokens, never interpreting a literal backslash-u
// as an escape. The standard parser validates the complete JSON grammar first.
func stringsIn(data []byte, replace func(string) ([]byte, error)) ([]byte, error) {
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); {
		if data[i] != '"' {
			out = append(out, data[i])
			i++
			continue
		}
		i++
		units := []uint16{}
		for data[i] != '"' {
			if data[i] != '\\' {
				r, size := utf8.DecodeRune(data[i:])
				units = append(units, Units(string(r))...)
				i += size
				continue
			}
			i++
			switch data[i] {
			case 'u':
				n, _ := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
				units = append(units, uint16(n))
				i += 5
				continue
			case 'b':
				units = append(units, '\b')
			case 'f':
				units = append(units, '\f')
			case 'n':
				units = append(units, '\n')
			case 'r':
				units = append(units, '\r')
			case 't':
				units = append(units, '\t')
			default:
				units = append(units, uint16(data[i]))
			}
			i++
		}
		i++
		encoded, err := replace(FromUnits(units))
		if err != nil {
			return nil, err
		}
		out = append(out, encoded...)
	}
	return out, nil
}

type substitutions struct {
	prefix string
	values map[string]string
	keys   map[string]string
}

func newSubstitutions(data []byte) *substitutions {
	s := &substitutions{prefix: "~aios.text16:", values: map[string]string{}, keys: map[string]string{}}
	_, _ = stringsIn(data, func(text string) ([]byte, error) {
		for strings.Contains(text, s.prefix) {
			s.prefix += "~"
		}
		return nil, nil
	})
	return s
}

func (s *substitutions) mask(text string) string {
	if key, ok := s.keys[text]; ok {
		return key
	}
	key := s.prefix + strconv.Itoa(len(s.values))
	s.values[key] = text
	s.keys[text] = key
	return key
}

// Decode preserves number spellings for JavaScript argument coercion.
func Decode(data []byte) (any, error) {
	var value any
	err := unmarshal(data, &value, true)
	return value, err
}

// Unmarshal follows encoding/json's number and field rules. String values and
// map keys retain isolated UTF-16 units. RawMessage fields retain valid JSON.
func Unmarshal(data []byte, target any) error { return unmarshal(data, target, false) }

func unmarshal(data []byte, target any, numbers bool) error {
	if !json.Valid(data) {
		var invalid any
		return json.Unmarshal(data, &invalid)
	}
	s := newSubstitutions(data)
	masked, err := stringsIn(data, func(text string) ([]byte, error) {
		if !validUTF8(text) {
			return json.Marshal(s.mask(text))
		}
		return Quote(text)
	})
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(masked))
	if numbers {
		decoder.UseNumber()
	}
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if len(s.values) == 0 {
		return nil
	}
	return restore(reflect.ValueOf(target), s.values)
}

func restore(value reflect.Value, values map[string]string) error {
	if !value.IsValid() {
		return nil
	}
	if value.Type() == reflect.TypeFor[json.RawMessage]() && value.CanSet() && !value.IsNil() {
		raw, err := restoreJSON(value.Bytes(), values)
		value.SetBytes(raw)
		return err
	}
	switch value.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !value.IsNil() {
			copy := reflect.New(value.Elem().Type()).Elem()
			copy.Set(value.Elem())
			if err := restore(copy, values); err != nil {
				return err
			}
			if value.Kind() == reflect.Pointer {
				value.Elem().Set(copy)
			} else if value.CanSet() {
				value.Set(copy)
			}
		}
	case reflect.String:
		if text, ok := values[value.String()]; ok && value.CanSet() {
			value.SetString(text)
		}
	case reflect.Map:
		for _, key := range value.MapKeys() {
			item := reflect.New(value.Type().Elem()).Elem()
			item.Set(value.MapIndex(key))
			if err := restore(item, values); err != nil {
				return err
			}
			newKey := reflect.New(key.Type()).Elem()
			newKey.Set(key)
			if err := restore(newKey, values); err != nil {
				return err
			}
			value.SetMapIndex(key, reflect.Value{})
			value.SetMapIndex(newKey, item)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < value.Len(); i++ {
			if err := restore(value.Index(i), values); err != nil {
				return err
			}
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if value.Field(i).CanSet() {
				if err := restore(value.Field(i), values); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func restoreJSON(data []byte, values map[string]string) ([]byte, error) {
	return stringsIn(data, func(text string) ([]byte, error) {
		if original, ok := values[text]; ok {
			text = original
		}
		return Quote(text)
	})
}

// Marshal preserves strings and keys before the standard encoder can replace
// WTF-8. Preflight retains standard errors (cycles, unsupported types, numbers).
// Custom json.Marshalers own their JSON representation, as with encoding/json.
func Marshal(value any) ([]byte, error) {
	ordinary, err := json.Marshal(value)
	if err != nil {
		var source *ValueError
		if errors.As(err, &source) {
			return nil, source
		}
		return nil, err
	}
	s := newSubstitutions(ordinary)
	masked, err := maskValue(reflect.ValueOf(value), s)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(masked.Interface())
	if err != nil {
		return nil, err
	}
	return restoreJSON(data, s.values)
}

func MarshalIndent(value any, prefix, indent string) ([]byte, error) {
	data, err := Marshal(value)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = json.Indent(&out, data, prefix, indent)
	return out.Bytes(), err
}

func maskValue(value reflect.Value, s *substitutions) (reflect.Value, error) {
	if !value.IsValid() {
		return reflect.ValueOf((*any)(nil)), nil
	}
	if value.CanInterface() {
		if _, ok := value.Interface().(json.Marshaler); ok {
			return value, nil
		}
		if _, ok := value.Interface().(encoding.TextMarshaler); ok {
			return value, nil
		}
	}
	out := reflect.New(value.Type()).Elem()
	out.Set(value)
	switch value.Kind() {
	case reflect.String:
		text := value.String()
		if _, err := Quote(text); err != nil {
			return reflect.Value{}, err
		}
		if !validUTF8(text) {
			out.SetString(s.mask(text))
		}
	case reflect.Interface, reflect.Pointer:
		if !value.IsNil() {
			item, err := maskValue(value.Elem(), s)
			if err != nil {
				return reflect.Value{}, err
			}
			if value.Kind() == reflect.Pointer {
				out.Set(reflect.New(item.Type()))
				out.Elem().Set(item)
			} else {
				out.Set(item)
			}
		}
	case reflect.Map:
		if value.IsNil() {
			break
		}
		out.Set(reflect.MakeMapWithSize(value.Type(), value.Len()))
		for _, key := range value.MapKeys() {
			newKey, err := maskValue(key, s)
			if err != nil {
				return reflect.Value{}, err
			}
			item, err := maskValue(value.MapIndex(key), s)
			if err != nil {
				return reflect.Value{}, err
			}
			out.SetMapIndex(newKey, item)
		}
	case reflect.Slice, reflect.Array:
		if value.Kind() == reflect.Slice {
			if value.IsNil() {
				break
			}
			out.Set(reflect.MakeSlice(value.Type(), value.Len(), value.Len()))
		}
		for i := 0; i < value.Len(); i++ {
			item, err := maskValue(value.Index(i), s)
			if err != nil {
				return reflect.Value{}, err
			}
			out.Index(i).Set(item)
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if out.Field(i).CanSet() && value.Type().Field(i).PkgPath == "" {
				item, err := maskValue(value.Field(i), s)
				if err != nil {
					return reflect.Value{}, err
				}
				out.Field(i).Set(item)
			}
		}
	}
	return out, nil
}

// validUTF8 intentionally distinguishes isolated UTF-16 from scalar text.
func validUTF8(text string) bool {
	for len(text) > 0 {
		r, size := next(text)
		if r >= 0xd800 && r <= 0xdfff {
			return false
		}
		text = text[size:]
	}
	return true
}
