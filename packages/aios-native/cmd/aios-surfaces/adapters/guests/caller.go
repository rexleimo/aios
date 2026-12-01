package guests

import (
	"context"
	"fmt"

	g "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
)

// CallerCallbacks uses the original caller's existing synchronous callback
// transport. It never serializes a closure, getter or caller-owned value.
type CallerCallbacks struct {
	Call func(context.Context, g.ViewPrimitiveRequest) (g.ViewPrimitiveResult, error)
}

func (c CallerCallbacks) ExecuteView(ctx context.Context, request g.ViewPrimitiveRequest) (g.ViewPrimitiveResult, error) {
	if err := ctx.Err(); err != nil {
		return g.ViewPrimitiveResult{}, err
	}
	if c.Call == nil {
		return g.ViewPrimitiveResult{}, fmt.Errorf("original caller callback unavailable")
	}
	return c.Call(ctx, request)
}
