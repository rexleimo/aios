package values_test

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/protocol/values"
)

func TestJavaScriptWireRoundTripThroughGoPreservesEveryTag(t *testing.T) {
	cmd := exec.Command("node", "../../../../sdk/memo/tests/values.test.mjs", "--emit")
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Node codec: %v %s", err, raw)
	}
	var input values.Value
	if err = json.Unmarshal(raw, &input); err != nil {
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
