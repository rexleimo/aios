package execution_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type pureExpected struct {
	Ok, Present bool
	Value       json.RawMessage
	Error       string
}
type pureCase struct {
	Request  json.RawMessage
	Raw      string
	Command  turn.Command
	Expected pureExpected
}
type pureCases struct {
	SDK, Skill, Agent []pureCase
	Pi                []struct {
		Raw      string
		Expected json.RawMessage
	}
}

func pureFixture(t *testing.T) pureCases {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fixtureRoot(), "pure.json"))
	if err != nil {
		t.Fatal("frozen original Node calibration required:", err)
	}
	var cases pureCases
	if err := text16.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}
func equalJSON(t *testing.T, actual, expected []byte) {
	t.Helper()
	var a, b any
	if err := text16.Unmarshal(actual, &a); err != nil {
		t.Fatal(err)
	}
	if err := text16.Unmarshal(expected, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("actual %s\nexpected %s", actual, expected)
	}
}
func TestEXEC_A01_A05_SDKFrozenNodeDifferential(t *testing.T) {
	for i, c := range pureFixture(t).SDK {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			result, err := turn.SDK(c.Request)
			if (err == nil) != c.Expected.Ok {
				t.Fatalf("request %s\nerror %v\nexpected %+v", c.Request, err, c.Expected)
			}
			if err != nil {
				return
			}
			var out struct {
				Present bool
				Value   json.RawMessage
			}
			if err := text16.Unmarshal(result, &out); err != nil {
				t.Fatal(err)
			}
			if out.Present != c.Expected.Present {
				t.Fatalf("presence mismatch: %s", c.Request)
			}
			if out.Present {
				equalJSON(t, out.Value, c.Expected.Value)
			}
		})
	}
}
func TestEXEC_A10_PiFrozenNodeDifferential(t *testing.T) {
	for i, c := range pureFixture(t).Pi {
		t.Run(strconv.Itoa(i), func(t *testing.T) { equalJSON(t, clients.ParsePi(c.Raw).JSON, c.Expected) })
	}
}
func TestEXEC_A08_A09_StrictProtocolFrozenNodeDifferential(t *testing.T) {
	cases := pureFixture(t)
	for name, rows := range map[string][]pureCase{"skill": cases.Skill, "agent": cases.Agent} {
		for i, c := range rows {
			t.Run(name+"/"+strconv.Itoa(i), func(t *testing.T) {
				var out map[string]json.RawMessage
				var err error
				if name == "skill" {
					out, err = turn.ParseSkill(c.Raw, c.Command)
				} else {
					out, err = turn.ParseAgent(c.Raw, c.Command)
				}
				if (err == nil) != c.Expected.Ok {
					t.Fatalf("protocol %s\nerror %v\nexpected %+v", c.Raw, err, c.Expected)
				}
				if err != nil {
					return
				}
				raw, _ := text16.Marshal(out)
				equalJSON(t, raw, c.Expected.Value)
			})
		}
	}
}
