package plan

import (
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func checkStrings(values ...Value) error {
	for _, value := range values {
		if err := value.CheckCoercion(); err != nil {
			return err
		}
	}
	return nil
}
func ValidateTasks(raw Value) error {
	for _, task := range List(raw.Get("tasks")) {
		if task.Kind == j.Null {
			return fmt.Errorf("Cannot read properties of null (reading 'id')")
		}
		for _, key := range []string{"id", "title", "acceptance", "contextRevision", "contextCandidateConfirmationId"} {
			if err := task.Get(key).CheckCoercion(); err != nil {
				return err
			}
		}
		for _, key := range []string{"dependsOn", "targets", "allowedWrites", "interfaces", "verification"} {
			if err := checkStrings(List(task.Get(key))...); err != nil {
				return err
			}
		}
		for _, item := range List(task.Get("contextRequirements")) {
			if item.Kind != j.Object {
				continue
			}
			for _, key := range []string{"ref", "path", "reason", "expectedHash"} {
				if err := item.Get(key).CheckCoercion(); err != nil {
					return err
				}
			}
			if err := checkStrings(List(item.Get("verification"))...); err != nil {
				return err
			}
		}
	}
	return raw.Get("contextRevision").CheckCoercion()
}
func ValidateBuild(raw Value) error {
	if err := ValidateTasks(raw); err != nil {
		return err
	}
	for _, key := range []string{"title", "objective", "workItemId", "sessionId"} {
		if err := raw.Get(key).CheckCoercion(); err != nil {
			return err
		}
	}
	if err := checkStrings(List(raw.Get("skills"))...); err != nil {
		return err
	}
	for _, item := range List(raw.Get("evidence")) {
		if item.Kind == j.Null {
			return fmt.Errorf("Cannot read properties of null (reading 'kind')")
		}
		if err := item.Get("value").CheckCoercion(); err != nil {
			return err
		}
	}
	return nil
}

// ValidateStartCommand runs before acquiring a writer, preserving the source's
// refusal order and zero-write behavior for invalid declared identities.
func ValidateStartCommand(options Value) error {
	if !j.First(options.Get("title"), options.Get("task"), options.Get("objective")).Truthy() {
		return fmt.Errorf("plan start requires --title or --task")
	}
	if options.Get("workItem").Kind == j.String {
		_, err := Canonical(S(options.Get("workItem")))
		return err
	}
	return nil
}
