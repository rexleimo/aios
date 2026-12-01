package operations_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"os"
	"reflect"
	"testing"
)

type fixtureBinding string

func (f fixtureBinding) BindPhase(context.Context, string, dag.Plan, dag.Job, dag.Phase) (operations.Binding, error) {
	switch f {
	case "throw":
		return operations.Binding{}, errors.New("fixture-bind-error")
	case "reject":
		return operations.Binding{Reason: "fixture-rejected"}, nil
	default:
		return operations.Binding{OK: true}, nil
	}
}
func TestLaunchGateSourceOracles(t *testing.T) {
	raw, err := os.ReadFile("data/source.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Gates []struct {
			Input struct {
				Job           dag.Job
				Phase         dag.Phase
				RootDir, Mode string
			}
			Expected json.RawMessage
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	for _, v := range data.Gates {
		in := v.Input
		got := operations.EvaluateLaunchGate(context.Background(), in.RootDir, dag.Plan{}, in.Job, in.Phase, fixtureBinding(in.Mode))
		var binding any
		if got.Binding != nil {
			binding = map[string]any{"ok": got.Binding.OK, "reason": got.Binding.Reason}
		}
		projection := map[string]any{"ok": got.OK, "reason": got.Reason, "binding": binding}
		encoded, _ := json.Marshal(projection)
		var a, b any
		if err = json.Unmarshal(encoded, &a); err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(v.Expected, &b); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("input %+v\nactual %s\nexpected %s", in, encoded, v.Expected)
		}
	}
	t.Logf("%d source launch-gate projections; authority binding integration remains separate", len(data.Gates))
}
