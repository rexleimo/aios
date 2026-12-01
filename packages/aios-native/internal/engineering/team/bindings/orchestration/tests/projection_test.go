package orchestration_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/clarity"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/routing"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func compareProjection(t *testing.T, got, want j.Value) {
	t.Helper()
	gb, err := j.Stringify(got, 0)
	if err != nil {
		t.Fatal(err)
	}
	wb, err := j.Stringify(want, 0)
	if err != nil {
		t.Fatal(err)
	}
	var actual, expected any
	if err = text16.Unmarshal(gb, &actual); err != nil {
		t.Fatal(err)
	}
	if err = text16.Unmarshal(wb, &expected); err != nil {
		t.Fatal(err)
	}
	diffs := []string{}
	differences("projection", actual, expected, &diffs)
	if len(diffs) > 0 {
		t.Fatal(strings.Join(diffs, "\n"))
	}
}
func sourceFixture(t *testing.T, name string) j.Value {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), name))
	if err != nil {
		t.Fatal(err)
	}
	value, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}
func TestNativeRoleRoutingAllOriginalModelOverrides(t *testing.T) {
	fixture := sourceFixture(t, "model-source-fixtures.json")
	var clients sourceClientView
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "model-clients-source-fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = text16.Unmarshal(raw, &clients); err != nil {
		t.Fatal(err)
	}
	for n, row := range fixture.Get("cases").Items {
		t.Run(row.Get("role").Text+"/"+j.Num(float64(n)).JSString(), func(t *testing.T) {
			env := map[string]string{}
			for _, key := range row.Get("env").Keys() {
				env[key] = row.Get("env").Get(key).Text
			}
			actual, err := routing.Role(context.Background(), row.Get("role").Text, row.Get("description").Text, env, clients)
			if err != nil {
				t.Fatal(err)
			}
			compareProjection(t, actual, row.Get("expected"))
		})
	}
}
func TestNativeClarityOriginalThresholdsSignalsNegationAndUTF16(t *testing.T) {
	fixture := sourceFixture(t, "clarity-source-fixtures.json")
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			env := map[string]string{}
			for _, key := range row.Get("env").Keys() {
				env[key] = row.Get("env").Get(key).Text
			}
			input := row.Get("input")
			actual := clarity.Evaluate(input.Get("sessionId").Text, input.Get("learnEvalReport"), input.Get("dispatchRun"), env)
			compareProjection(t, actual, row.Get("expected"))
		})
	}
}
