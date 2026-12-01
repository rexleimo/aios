// Package browser declares the consumer-owned boundary used by the fixture.
// Parent binds the same signatures at Browser's actual composition point.
package browser

import "context"

type Configuration interface {
	PlanServerEdits(context.Context, []byte) ([]byte, error)
	WriteChecked(context.Context, []byte) ([]byte, error)
	WriteCheckedWithRevision(context.Context, []byte, func(context.Context) (bool, error)) ([]byte, error)
}
