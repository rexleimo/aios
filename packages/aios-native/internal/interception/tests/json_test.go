package interception_test

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"testing"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestOrderedJSONPublicOracle(t *testing.T) {
	inputs := []string{
		`{"z":1,"2":"two","1":"one","01":"zero","4294967295":5,"0":0,"z":2,"a":-0}`,
		`{"__proto__":{"x":1},"constructor":2,"a":1,"b":2,"a":3,"10":10,"2":2}`,
		`{"x":1000000000000000128,"big":9007199254740993,"small":1e-7,"edge":0.000001,"e":1e21,"a":1e20,"max":1.7976931348623157e308,"overflow":1e400}`,
		`{"\ud800":"\udfff","emoji":"\ud83d\ude00","escaped":"\\ud800","html":"<>&","lines":"\u2028\u2029"}`,
		`[null,true,false,{},[],"",-0,5e-324,2.2250738585072014e-308]`,
	}
	rng := rand.New(rand.NewSource(2726))
	for n := 0; n < 2000; n++ {
		f := math.Float64frombits(rng.Uint64())
		if !math.IsNaN(f) && !math.IsInf(f, 0) {
			inputs = append(inputs, strconv.FormatFloat(f, 'g', -1, 64))
		}
	}
	cases := []oracleCase{}
	for _, input := range inputs {
		for _, indent := range []int{0, 2} {
			cases = append(cases, oracleCase{Operation: "stringify", InputJSON: fmt.Sprintf(`{"value":%s,"indent":%d}`, input, indent)})
		}
	}
	results := oracle(t, cases)
	for n, c := range cases {
		v := parse(t, c.InputJSON)
		actual, err := j.Stringify(v.Get("value"), int(v.Get("indent").Num))
		if err != nil {
			t.Fatal(err)
		}
		expected := parse(t, results[n].ValueJSON).Text
		if string(actual) != expected {
			t.Fatalf("case %d input %s\nGo: %s\nJS: %s", n, c.InputJSON, actual, expected)
		}
	}
}
func TestRawJSONAndInvalidInput(t *testing.T) {
	input := `{ "z":1e2,"a":-0,"z":3,"x":"\ud800" }`
	v := parse(t, input)
	raw, e := v.RawJSON()
	if e != nil || string(raw) != input {
		t.Fatalf("raw token %s %v", raw, e)
	}
	if got := v.Keys(); len(got) != 3 || got[0] != "z" || v.Get("z").Num != 3 {
		t.Fatalf("duplicate keys %#v", got)
	}
	for _, invalid := range []string{"", `{`, `[1,]`, `{"x":01}`, `true false`, `"\x"`} {
		if _, e := j.Parse([]byte(invalid)); e == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
}
