package text16_test

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestLosslessNestedStringsAndKeys(t *testing.T) {
	raw := []byte(`{"\ud800":{"provenance":["\udc00","\\ud800","\ud800\ud83d\ude00\udc00","\u0000", "~aios.text16:0", "~aios.text16:~0"]},"number":1.2300e+12}`)
	value, err := text16.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	row := value.(map[string]any)
	key := text16.FromUnits([]uint16{0xd800})
	items := row[key].(map[string]any)["provenance"].([]any)
	want := [][]uint16{{0xdc00}, {'\\', 'u', 'd', '8', '0', '0'}, {0xd800, 0xd83d, 0xde00, 0xdc00}, {0}, {'~', 'a', 'i', 'o', 's', '.', 't', 'e', 'x', 't', '1', '6', ':', '0'}}
	for i, units := range want {
		if got := text16.Units(items[i].(string)); !reflect.DeepEqual(got, units) {
			t.Fatalf("item %d got %x want %x", i, got, units)
		}
	}
	if row["number"] != json.Number("1.2300e+12") {
		t.Fatal("number spelling changed")
	}
	for _, indent := range []bool{false, true} {
		var encoded []byte
		if indent {
			encoded, err = text16.MarshalIndent(value, "", "  ")
		} else {
			encoded, err = text16.Marshal(value)
		}
		if err != nil {
			t.Fatal(err)
		}
		roundTrip, err := text16.Decode(encoded)
		if err != nil || !reflect.DeepEqual(value, roundTrip) {
			t.Fatalf("round trip changed nested JSON: %s: %v", encoded, err)
		}
	}
}

func TestDuplicateSurrogateKeysKeepLastValue(t *testing.T) {
	var row map[string]any
	if err := text16.Unmarshal([]byte(`{"\ud800":"first","\ud800":"last"}`), &row); err != nil {
		t.Fatal(err)
	}
	if len(row) != 1 || row[text16.FromUnits([]uint16{0xd800})] != "last" {
		t.Fatalf("duplicate-key semantics changed: %#v", row)
	}
}

func TestTypedFieldsAndRawJSON(t *testing.T) {
	type record struct {
		Text string            `json:"text"`
		Refs []string          `json:"refs"`
		Meta map[string]string `json:"meta"`
		Raw  json.RawMessage   `json:"raw"`
	}
	var got record
	if err := text16.Unmarshal([]byte(`{"text":"\ud800","refs":["\udc00"],"meta":{"\ud800":"\udc00"},"raw":{"x":"\ud800"}}`), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(text16.Units(got.Text), []uint16{0xd800}) || string(got.Raw) != `{"x":"\ud800"}` {
		t.Fatalf("typed decode lost units: %#v", got)
	}
	encoded, err := text16.Marshal(&got)
	if err != nil {
		t.Fatal(err)
	}
	var again record
	if err := text16.Unmarshal(encoded, &again); err != nil || !reflect.DeepEqual(got, again) {
		t.Fatalf("typed round trip: %s: %v", encoded, err)
	}
}

func TestStandardJSONErrorsRemainErrors(t *testing.T) {
	for _, raw := range []string{`"\uZZZZ"`, `"\ud80"`, `"\x20"`, "\"\n\"", `{"a":1,}`, `[01]`, `1 2`, `NaN`, ``, `"unterminated`} {
		if _, err := text16.Decode([]byte(raw)); err == nil {
			t.Errorf("accepted invalid JSON %q", raw)
		}
	}
	for _, value := range []any{math.NaN(), json.Number("01"), make(chan int), string([]byte{0xff})} {
		if _, err := text16.Marshal(value); err == nil {
			t.Errorf("accepted invalid JSON value %#v", value)
		}
	}
	cycle := map[string]any{}
	cycle["self"] = cycle
	if _, err := text16.Marshal(cycle); err == nil {
		t.Fatal("accepted cyclic object")
	}
	var value any
	if err := text16.Unmarshal([]byte(`1e9999`), &value); err == nil {
		t.Fatal("ordinary unmarshal must reject float64 overflow")
	}
	decoded, err := text16.Decode([]byte(`1e9999`))
	if err != nil || decoded != json.Number("1e9999") {
		t.Fatal("number-preserving decode changed standard number grammar")
	}
}
