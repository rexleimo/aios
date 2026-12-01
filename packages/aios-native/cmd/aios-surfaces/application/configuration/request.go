package configuration

import (
	"encoding/json"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Explicit JSON null is a configured default, whereas a missing createWith is
// undefined. A pointer decoded by encoding/json alone collapses that distinction.
func (key *RootKey) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := text16.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if name := fields["path"]; name != nil {
		if err := text16.Unmarshal(name, &key.Path); err != nil {
			return err
		}
	}
	key.CreateWith = nil
	if value, present := fields["createWith"]; present {
		parsed, err := values.Parse(value)
		if err != nil {
			return err
		}
		key.CreateWith = parsed
	}
	return nil
}
func (edit *Edit) UnmarshalJSON(raw []byte) error {
	type ordinary Edit
	var result ordinary
	if err := text16.Unmarshal(raw, &result); err != nil {
		return err
	}
	*edit = Edit(result)
	var fields map[string]json.RawMessage
	if err := text16.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if value, present := fields["entry"]; present {
		parsed, err := values.Parse(value)
		if err != nil {
			return err
		}
		edit.Entry = parsed
	}
	return nil
}
func stringList(items []string) *values.Value {
	result := values.NewArray()
	for _, item := range items {
		result.Items = append(result.Items, values.NewString(item))
	}
	return result
}

// SourceValue retains the original planner's field presence and member order.
// The peer envelope adds a snapshot separately and never changes this projection.
func (plan EditPlan) SourceValue() *values.Value {
	result := values.NewObject(values.Field("status", values.NewString(plan.Status)))
	if plan.Status == "planned" || plan.Status == "unchanged" {
		result.Set("text", values.NewString(plan.Text))
		outcomes := values.NewArray()
		for _, outcome := range plan.Outcomes {
			row := values.NewObject(values.Field("action", values.NewString(outcome.Action)))
			if outcome.Action != "ensure-root-keys" {
				row.Set("serverName", values.NewString(outcome.ServerName))
			}
			row.Set("status", values.NewString(outcome.Status))
			if outcome.Action == "ensure-root-keys" {
				row.Set("filled", stringList(outcome.Filled))
			}
			outcomes.Items = append(outcomes.Items, row)
		}
		result.Set("outcomes", outcomes)
		result.Set("createdBucket", values.NewBool(plan.CreatedBucket))
		result.Set("createdRootKeys", stringList(plan.CreatedRootKeys))
		result.Set("changed", values.NewBool(plan.Changed))
		return result
	}
	result.Set("reason", values.NewString(plan.Reason))
	if plan.Reason == "landing-file-missing" {
		result.Set("filePath", values.NewString(plan.Original.Path))
	}
	if plan.UnknownFields != nil {
		result.Set("unknownFields", stringList(plan.UnknownFields))
	}
	if plan.MissingRootKeys != nil {
		result.Set("missingRootKeys", stringList(plan.MissingRootKeys))
	}
	if plan.Outcomes != nil {
		rows := values.NewArray()
		for _, outcome := range plan.Outcomes {
			row := values.NewObject(values.Field("action", values.NewString(outcome.Action)))
			if outcome.Action != "ensure-root-keys" {
				row.Set("serverName", values.NewString(outcome.ServerName))
			}
			row.Set("status", values.NewString(outcome.Status))
			if outcome.Action == "ensure-root-keys" {
				row.Set("filled", stringList(outcome.Filled))
			}
			rows.Items = append(rows.Items, row)
		}
		result.Set("outcomes", rows)
	}
	return result
}
