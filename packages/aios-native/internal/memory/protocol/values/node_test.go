package values_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/protocol/values"
)

// Frozen wire payload emitted by the legacy JS memo value codec covering
// null, undefined, -0, NaN, -Infinity, ordered object (with __proto__ and
// lone surrogate), Date(NaN), Map, Set, Float32Array, and Buffer.
const jsWireRoundTripVector = `{"t":"array","v":[{"t":"null"},{"t":"undefined"},{"t":"number","v":"8000000000000000"},{"t":"number","v":"7ff8000000000000"},{"t":"number","v":"fff0000000000000"},{"t":"object","v":[[{"t":"string","v":"MgA="},{"t":"undefined"}],[{"t":"string","v":"MQAwAA=="},{"t":"bigint","v":"12"}],[{"t":"string","v":"egA="},{"t":"number","v":"3ff0000000000000"}],[{"t":"string","v":"cwB1AHIAcgBvAGcAYQB0AGUA"},{"t":"string","v":"ANg="}],[{"t":"string","v":"XwBfAHAAcgBvAHQAbwBfAF8A"},{"t":"string","v":"bwB3AG4AIABwAHIAbwBwAGUAcgB0AHkA"}]]},{"t":"date","v":"7ff8000000000000"},{"t":"map","v":[[{"t":"string","v":"egA="},{"t":"bigint","v":"12"}],[{"t":"string","v":"YQA="},{"t":"bool","v":false}]]},{"t":"set","v":[{"t":"string","v":"egA="},{"t":"string","v":"YQA="}]},{"t":"vector","v":["Float32Array","AAAAgKuqqj4="]},{"t":"vector","v":["Buffer","AP8="]}]}`

func TestJavaScriptWireRoundTripThroughGoPreservesEveryTag(t *testing.T) {
	raw := []byte(jsWireRoundTripVector)
	var input values.Value
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	decoded, err := values.Decode(input)
	if err != nil {
		t.Fatal(err)
	}
	output, err := values.Encode(decoded)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if err = json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(encoded, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("wire changed\nNode %s\nGo %s", raw, encoded)
	}
}
