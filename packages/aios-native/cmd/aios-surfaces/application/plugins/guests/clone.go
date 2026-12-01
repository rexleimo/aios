package guests

import (
	"context"
	"encoding/json"
	"fmt"
)

// Clone uses the same admitted interpreter and graph codec as hook invocation.
// The JSON envelope transports references; the interpreter's structuredClone
// primitive determines cloneability and preserves the actual object graph.
func (h Host) Clone(ctx context.Context, graph Graph) (Graph, Lifecycle, error) {
	if err := ctx.Err(); err != nil {
		return nil, Lifecycle{}, err
	}
	if h.Interpreter == nil {
		return nil, Lifecycle{}, fmt.Errorf("external guest interpreter unavailable")
	}
	result, life, err := h.Interpreter.Execute(ctx, PrimitiveRequest{Operation: "clone", Arguments: graph})
	if err != nil {
		return nil, life, err
	}
	if !life.ReadersJoined || !life.InputJoined || !life.OwnedTreeGone {
		return nil, life, fmt.Errorf("external guest lifetime unproven")
	}
	if result.Phase != "complete" {
		return nil, life, &Failure{Phase: result.Phase, Name: result.ErrorName, Message: result.ErrorMessage}
	}
	if !json.Valid(result.Value) {
		return nil, life, fmt.Errorf("external guest returned invalid graph")
	}
	return append(Graph(nil), result.Value...), life, nil
}
