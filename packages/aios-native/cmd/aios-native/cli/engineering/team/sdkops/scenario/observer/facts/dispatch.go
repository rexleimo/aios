package facts

import (
	"encoding/json"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Dispatch reads the actual canonical scheduler runs and re-derives the
// observed facts independently of the candidate's own assertions.
func Dispatch(op string, raw json.RawMessage) (map[string]any, error) {
	var value fixtures.DispatchResult
	if err := text16.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	fields := map[string]any{"order": value.Order}
	index := map[string]int{}
	for position, id := range value.Order {
		index[id] = position
	}
	if c, ok := index["c"]; ok {
		a, hasA := index["a"]
		b, hasB := index["b"]
		fields["cAfterDependencies"] = hasA && hasB && c > a && c > b
	}
	for _, run := range value.Runs {
		if run.ID == "child" {
			fields["childStatus"] = run.Status
		}
		if run.Status == "blocked" {
			if _, exists := fields["reason"]; !exists {
				fields["reason"] = run.Output.Error
			}
		}
	}
	return fields, nil
}
