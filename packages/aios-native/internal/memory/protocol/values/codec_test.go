package values_test

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/protocol/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestWirePreservesValueKindsBitsOrderAndUndefined(t *testing.T) {
	ordered := text16.Ordered(text16.Field{Key: "z", Value: 1}, text16.Field{Key: "10", Value: text16.BigInt("12")}, text16.Field{Key: "2", Value: text16.Undefined{}}, text16.Field{Key: "surrogate", Value: text16.FromUnits([]uint16{0xd800})})
	input := []any{nil, text16.Undefined{}, math.Copysign(0, -1), math.Float64frombits(0x7ff8000000000001), math.Inf(-1), ordered, text16.Date{Milliseconds: math.NaN()}, text16.JSMap{Entries: [][2]any{{"z", text16.BigInt("12")}, {"a", false}}}, text16.JSSet{Values: []any{"z", "a"}}, text16.Vector{Kind: "Float32Array", Bytes: []byte{0, 0, 0, 128}}, text16.Handle{ID: "callback-1", Kind: "embedder"}}
	encoded, err := values.Encode(input)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(encoded)
	if err != nil {
		t.Fatal(err)
	}
	var message values.Value
	if err = json.Unmarshal(raw, &message); err != nil {
		t.Fatal(err)
	}
	decoded, err := values.Decode(message)
	if err != nil {
		t.Fatal(err)
	}
	got := decoded.([]any)
	for _, i := range []int{2, 3, 4} {
		if math.Float64bits(got[i].(float64)) != math.Float64bits(input[i].(float64)) {
			t.Fatalf("number bits lost at %d", i)
		}
	}
	object := got[5].(*text16.Object)
	if !reflect.DeepEqual(object.Keys(), []string{"2", "10", "z", "surrogate"}) {
		t.Fatal(object.Keys())
	}
	value, _ := object.Get("10")
	if value != text16.BigInt("12") {
		t.Fatal(value)
	}
	surrogate, _ := object.Get("surrogate")
	if !reflect.DeepEqual(text16.Units(surrogate.(string)), []uint16{0xd800}) {
		t.Fatal(surrogate)
	}
	for _, i := range []int{7, 8, 9, 10} {
		if !reflect.DeepEqual(input[i], got[i]) {
			t.Fatalf("kind lost %d: %#v", i, got[i])
		}
	}
	if _, err = values.Encode(map[string]any{"z": 1}); err == nil {
		t.Fatal("ordinary map order silently guessed")
	}
	if _, err = text16.Stringify(object); err == nil {
		t.Fatal("nested BigInt must retain serialization TypeError")
	}
}
