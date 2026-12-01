package provider

import "fmt"

type ValidationError struct{ Class, Message string }

func (e *ValidationError) Error() string   { return e.Message }
func (e *ValidationError) JSClass() string { return e.Class }
func TypeError(format string, args ...any) error {
	return &ValidationError{"TypeError", fmt.Sprintf(format, args...)}
}
