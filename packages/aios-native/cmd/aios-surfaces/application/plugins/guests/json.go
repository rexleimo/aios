package guests

import (
	"context"
	"encoding/json"
	"fmt"
)

// JSONElements applies the language's JSON.stringify primitive to each value in
// an argument array. Native callers retain selection/comparison policy. This
// never evaluates source and cannot invoke AIOS business code in the worker.
func (h Host) JSONElements(ctx context.Context, values Graph) (Graph, Lifecycle, error) {
	if err := ctx.Err(); err != nil {
		return nil, Lifecycle{}, err
	}
	if h.Interpreter == nil {
		return nil, Lifecycle{}, fmt.Errorf("external guest interpreter unavailable")
	}
	result, life, err := h.Interpreter.Execute(ctx, PrimitiveRequest{Operation: "json-elements", Arguments: values})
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
	return result.Value, life, nil
}
