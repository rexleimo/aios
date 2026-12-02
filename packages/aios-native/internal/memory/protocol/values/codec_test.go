package values_test

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/protocol/values"
)

func TestWireRoundTripPreservesPureGoValues(t *testing.T) {
	type sampleDTO struct {
		ID   string   `json:"id"`
		Tags []string `json:"tags"`
	}
	input := []any{
		nil,
		true,
		"hello 世界",
		42.5,
		math.Copysign(0, -1),
		math.NaN(),
		math.Inf(-1),
		map[string]any{"b": 2, "a": "alpha"},
		sampleDTO{ID: "m1", Tags: []string{"go", "pure"}},
	}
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
	if got[0] != nil || got[1] != true || got[2] != "hello 世界" || got[3] != 42.5 {
		t.Fatalf("scalar mismatch: %#v", got[:4])
	}
	if !math.Signbit(got[4].(float64)) || got[4].(float64) != 0 {
		t.Fatalf("expected -0, got %v", got[4])
	}
	if !math.IsNaN(got[5].(float64)) {
		t.Fatalf("expected NaN, got %v", got[5])
	}
	if !math.IsInf(got[6].(float64), -1) {
		t.Fatalf("expected -Inf, got %v", got[6])
	}
	wantMap := map[string]any{"a": "alpha", "b": float64(2)}
	if !reflect.DeepEqual(got[7], wantMap) {
		t.Fatalf("map mismatch: got %#v, want %#v", got[7], wantMap)
	}
	wantDTO := map[string]any{"id": "m1", "tags": []any{"go", "pure"}}
	if !reflect.DeepEqual(got[8], wantDTO) {
		t.Fatalf("dto mismatch: got %#v, want %#v", got[8], wantDTO)
	}
}
