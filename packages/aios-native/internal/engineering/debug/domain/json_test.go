package domain

import (
	"math"
	"testing"
)

func TestParseAndStringifyPreserveOrderAndHTML(t *testing.T) {
	raw := `{"z":1,"a":"<>&","nested":{"b":true,"a":null},"arr":[1,"x",false]}`
	v, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	got, err := Stringify(v, 0)
	if err != nil {
		t.Fatalf("Stringify failed: %v", err)
	}
	if string(got) != raw {
		t.Fatalf("roundtrip mismatch:\ngot  %s\nwant %s", got, raw)
	}

	if _, err := Parse([]byte(`{"a":1} trailing`)); err == nil {
		t.Fatal("expected trailing data error")
	}
	if _, err := Parse([]byte(``)); err == nil {
		t.Fatal("expected empty input error")
	}
}

func TestUndefinedOmittedInObjectsAndNullInArrays(t *testing.T) {
	obj := O(
		F("keep", S("ok")),
		F("drop", U),
		F("arr", A(N(1), U, B(true))),
		F("nan", N(math.NaN())),
	)
	got, err := Stringify(obj, 0)
	if err != nil {
		t.Fatalf("Stringify failed: %v", err)
	}
	want := `{"keep":"ok","arr":[1,null,true],"nan":null}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if _, err := Stringify(U, 0); err == nil {
		t.Fatal("expected error when stringifying undefined root")
	}
}

func TestFormatNumberAndScalars(t *testing.T) {
	if got := FormatNumber(9007199254740991); got != "9007199254740991" {
		t.Fatalf("FormatNumber safeint = %q", got)
	}
	if got := FormatNumber(math.Copysign(0, -1)); got != "0" {
		t.Fatalf("FormatNumber -0 = %q", got)
	}
	if got := N(42).StringValue(); got != "42" {
		t.Fatalf("StringValue(42) = %q", got)
	}
	if got := S(" 3.5 ").NumberValue(); got != 3.5 {
		t.Fatalf("NumberValue(' 3.5 ') = %v", got)
	}
	if !math.IsNaN(U.NumberValue()) {
		t.Fatalf("expected NaN for undefined NumberValue, got %v", U.NumberValue())
	}
}
