package scheduling

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func sourceValue(value any) (j.Value, error) {
	raw, err := text16.Marshal(value)
	if err != nil {
		return j.Value{}, err
	}
	return j.Parse(raw)
}
func sourceText(value any) string {
	if value == nil {
		return ""
	}
	v, err := sourceValue(value)
	if err != nil || v.Nullish() {
		return ""
	}
	return text16.TrimSpace(v.JSString())
}
func validateStrings(input map[string]any) error {
	v, err := sourceValue(input)
	if err != nil {
		return err
	}
	for _, key := range []string{"sessionId", "outcome", "failureClass", "stage", "taskId", "summary", "nextAction", "backoffAction", "checkpointStatus", "createdAt"} {
		if err := v.Get(key).CheckCoercion(); err != nil {
			return err
		}
	}
	for _, key := range []string{"evidence", "keyChanges", "keyLearnings"} {
		if values := v.Get(key); values.Kind == j.Array {
			for _, item := range values.Items {
				if err := item.CheckCoercion(); err != nil {
					return err
				}
			}
		}
	}
	report := v.Get("selfReport")
	if report.Kind == j.Object {
		for _, key := range []string{"blockedReason", "summary"} {
			if err := report.Get(key).CheckCoercion(); err != nil {
				return err
			}
		}
	}
	return nil
}
