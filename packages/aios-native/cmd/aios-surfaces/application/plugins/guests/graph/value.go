// Package graph selects and combines tagged transport values without cloning,
// invoking getters, or reducing structured-clone values to ordinary JSON.
package graph

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const Schema = "aios.external-guest.graph.v1"

type document struct {
	Schema string            `json:"schema"`
	Root   json.RawMessage   `json:"root"`
	Nodes  []json.RawMessage `json:"nodes"`
}
type Value struct {
	doc  *document
	root json.RawMessage
}

func Parse(raw []byte) (Value, error) {
	var doc document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Value{}, err
	}
	if doc.Schema != Schema || doc.Nodes == nil || !json.Valid(doc.Root) {
		return Value{}, fmt.Errorf("Invalid guest graph")
	}
	return Value{&doc, doc.Root}, nil
}
func Undefined() Value { return Value{root: json.RawMessage(`{"tag":"undefined"}`)} }
func (v Value) raw() json.RawMessage {
	if len(v.root) == 0 {
		return Undefined().root
	}
	return v.root
}
func (v Value) Tag() string {
	var r struct{ Tag string }
	_ = json.Unmarshal(v.raw(), &r)
	return r.Tag
}
func (v Value) String() (string, bool) {
	var r struct {
		Tag   string
		Units []uint16
	}
	if json.Unmarshal(v.raw(), &r) != nil || r.Tag != "string" {
		return "", false
	}
	return text16.FromUnits(r.Units), true
}
func (v Value) node() (map[string]json.RawMessage, error) {
	var ref struct{ Ref *int }
	if err := json.Unmarshal(v.raw(), &ref); err != nil {
		return nil, err
	}
	if ref.Ref == nil {
		return nil, nil
	}
	id := *ref.Ref
	if v.doc == nil || id < 0 || id >= len(v.doc.Nodes) {
		return nil, fmt.Errorf("Invalid guest graph reference")
	}
	var node map[string]json.RawMessage
	if err := json.Unmarshal(v.doc.Nodes[id], &node); err != nil {
		return nil, err
	}
	var declared int
	if json.Unmarshal(node["id"], &declared) != nil || declared != id {
		return nil, fmt.Errorf("Invalid guest graph reference")
	}
	return node, nil
}
func (v Value) Property(key string) (Value, error) {
	if tag := v.Tag(); tag == "null" || tag == "undefined" {
		return Value{}, fmt.Errorf("Cannot read properties of %s (reading '%s')", tag, key)
	}
	node, err := v.node()
	if err != nil {
		return Value{}, err
	}
	var fields [][2]json.RawMessage
	if raw := node["fields"]; raw != nil {
		if err = json.Unmarshal(raw, &fields); err != nil {
			return Value{}, err
		}
	}
	for _, field := range fields {
		if name, ok := (Value{v.doc, field[0]}).String(); ok && name == key {
			return Value{v.doc, field[1]}, nil
		}
	}
	return Undefined(), nil
}
func (v Value) Index(index int) (Value, error) { return v.Property(strconv.Itoa(index)) }
func (v Value) Bytes() ([]byte, error) {
	nodes := []json.RawMessage{}
	if v.doc != nil {
		nodes = v.doc.Nodes
	}
	return json.Marshal(document{Schema: Schema, Root: v.raw(), Nodes: nodes})
}

// Pack rebases only transport reference IDs. Values from one document share its
// nodes, preserving aliases between body/context and within every rich object.
func Pack(values ...Value) ([]byte, error) {
	nodes := []json.RawMessage{}
	offsets := map[*document]int{}
	for _, value := range values {
		if value.doc == nil {
			continue
		}
		if _, exists := offsets[value.doc]; exists {
			continue
		}
		offsets[value.doc] = len(nodes)
		nodes = append(nodes, value.doc.Nodes...)
	}
	for doc, offset := range offsets {
		for i, raw := range doc.Nodes {
			var n map[string]any
			if err := json.Unmarshal(raw, &n); err != nil {
				return nil, err
			}
			rebase(n, offset)
			n["id"] = i + offset
			b, err := json.Marshal(n)
			if err != nil {
				return nil, err
			}
			nodes[offset+i] = b
		}
	}
	fields := make([][2]json.RawMessage, len(values))
	for i, value := range values {
		var r any
		if err := json.Unmarshal(value.raw(), &r); err != nil {
			return nil, err
		}
		if value.doc != nil {
			rebase(r, offsets[value.doc])
		}
		b, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		key, _ := json.Marshal(struct {
			Tag   string   `json:"tag"`
			Units []uint16 `json:"units"`
		}{"string", text16.Units(strconv.Itoa(i))})
		fields[i] = [2]json.RawMessage{key, b}
	}
	id := len(nodes)
	node, err := json.Marshal(struct {
		ID     int                  `json:"id"`
		Tag    string               `json:"tag"`
		Length int                  `json:"length"`
		Fields [][2]json.RawMessage `json:"fields"`
	}{id, "array", len(values), fields})
	if err != nil {
		return nil, err
	}
	nodes = append(nodes, node)
	root, _ := json.Marshal(map[string]int{"ref": id})
	return json.Marshal(document{Schema: Schema, Root: root, Nodes: nodes})
}
func rebase(value any, offset int) {
	switch value := value.(type) {
	case map[string]any:
		if id, ok := value["ref"].(float64); ok {
			value["ref"] = id + float64(offset)
		}
		for _, child := range value {
			rebase(child, offset)
		}
	case []any:
		for _, child := range value {
			rebase(child, offset)
		}
	}
}
