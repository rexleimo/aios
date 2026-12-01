package team_test

import (
	"encoding/json"
	team "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"testing"
)

func TestWorkOptionsSourceCoercionAndShape(t *testing.T) {
	raw, err := os.ReadFile("data/work-options.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Input, Env, Expected json.RawMessage
		Error                string
	}
	if err = json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for n, c := range cases {
		input, parseErr := j.Parse(c.Input)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		env, parseErr := j.Parse(c.Env)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		actual, callErr := team.NormalizeWorkValue(input, env)
		if c.Error != "" {
			if callErr == nil || callErr.Error() != c.Error {
				t.Fatalf("vector %d: error %v, source %s", n, callErr, c.Error)
			}
			continue
		}
		if callErr != nil {
			t.Fatal(n, callErr)
		}
		expected, parseErr := j.Parse(c.Expected)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		a, _ := j.Stringify(actual, 0)
		b, _ := j.Stringify(expected, 0)
		if string(a) != string(b) {
			t.Fatalf("vector %d input %s\nactual %s\nsource %s", n, c.Input, a, b)
		}
	}
	t.Logf("%d exact copied Node work-options vectors", len(cases))
}
