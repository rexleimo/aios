package plan

import (
	"fmt"
)

func ValidateTasks(raw Value) error {
	for _, task := range List(raw.Get("tasks")) {
		if task.Kind == NullKind {
			return fmt.Errorf("Cannot read properties of null (reading 'id')")
		}
	}
	return nil
}
func ValidateBuild(raw Value) error {
	if err := ValidateTasks(raw); err != nil {
		return err
	}
	for _, item := range List(raw.Get("evidence")) {
		if item.Kind == NullKind {
			return fmt.Errorf("Cannot read properties of null (reading 'kind')")
		}
	}
	return nil
}

// ValidateStartCommand runs before acquiring a writer, preserving the source's
// refusal order and zero-write behavior for invalid declared identities.
func ValidateStartCommand(options Value) error {
	if !First(options.Get("title"), options.Get("task"), options.Get("objective")).Truthy() {
		return fmt.Errorf("plan start requires --title or --task")
	}
	if options.Get("workItem").Kind == StringKind {
		_, err := Canonical(S(options.Get("workItem")))
		return err
	}
	return nil
}
