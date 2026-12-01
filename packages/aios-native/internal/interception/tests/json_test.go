package interception_test

import (
	"testing"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestOrderedJSONStringify(t *testing.T) {
	v, err := j.Parse([]byte(`{"z":1,"2":"two","1":"one","z":2,"a":-0}`))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := j.Stringify(v, 0)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"1":"one","2":"two","z":2,"a":0}`
	if string(actual) != want {
		t.Fatalf("got %s want %s", actual, want)
	}
}

func TestRawJSONAndInvalidInput(t *testing.T) {
	input := `{ "z":1e2,"a":-0,"z":3,"x":"\ud800" }`
	v, err := j.Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := v.RawJSON()
	if err != nil || string(raw) != input {
		t.Fatalf("raw token %s %v", raw, err)
	}
	if got := v.Keys(); len(got) != 3 || got[0] != "z" || v.Get("z").Num != 3 {
		t.Fatalf("duplicate keys %#v", got)
	}
	for _, invalid := range []string{"", `{`, `[1,]`, `{"x":01}`, `true false`, `"\x"`} {
		if _, err := j.Parse([]byte(invalid)); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
}
