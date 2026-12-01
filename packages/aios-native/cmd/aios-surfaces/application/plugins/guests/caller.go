package guests

import (
	"context"
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// View names one value retained by the original caller without traversing it.
// IDs are scoped to that caller and must never be reused across requests.
type View struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}
type ViewPrimitiveRequest struct {
	Operation     string `json:"operation"`
	Source        string `json:"source,omitempty"`
	Hook          string `json:"hook,omitempty"`
	LoadTimeoutMS int    `json:"loadTimeoutMs,omitempty"`
	Arguments     []View `json:"arguments,omitempty"`
	View          View   `json:"view,omitempty"`
	Key           string `json:"key,omitempty"`
}
type ViewPrimitiveResult struct {
	Phase        string `json:"phase"`
	Value        View   `json:"value"`
	Defined      bool   `json:"defined"`
	Text         string `json:"text"`
	Graph        Graph  `json:"graph,omitempty"`
	ErrorName    string `json:"errorName,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}

// ViewInterpreter invokes primitives in the caller that owns these views.
// The caller's process lifetime remains with its existing transport owner.
type ViewInterpreter interface {
	ExecuteView(context.Context, ViewPrimitiveRequest) (ViewPrimitiveResult, error)
}
type ViewRequest struct {
	Source        Source
	Hook          string
	Arguments     []View
	LoadTimeoutMS *int
}
type ViewOutcome struct {
	Result
	View View
}

func (h Host) InvokeView(ctx context.Context, request ViewRequest) (ViewOutcome, error) {
	if err := ctx.Err(); err != nil {
		return ViewOutcome{}, err
	}
	if h.Caller == nil {
		return ViewOutcome{}, fmt.Errorf("original caller interpreter unavailable")
	}
	if text16.TrimSpace(request.Source.Program) == "" {
		return ViewOutcome{Result: Result{OK: true}, View: View{Kind: "undefined"}}, nil
	}
	admitted, err := AdmitExternal(request.Source.Owner, request.Source.Program)
	if err != nil || admitted.SHA256 != request.Source.SHA256 {
		return ViewOutcome{}, fmt.Errorf("external guest source identity changed")
	}
	deadline := DefaultLoadTimeoutMS
	if request.LoadTimeoutMS != nil {
		deadline = *request.LoadTimeoutMS
	}
	primitive, err := h.Caller.ExecuteView(ctx, ViewPrimitiveRequest{Operation: "invoke", Source: admitted.Program, Hook: request.Hook, LoadTimeoutMS: deadline, Arguments: request.Arguments})
	if err != nil {
		return ViewOutcome{}, err
	}
	result, err := projectPrimitive(PrimitiveResult{Phase: primitive.Phase, ErrorName: primitive.ErrorName, ErrorMessage: primitive.ErrorMessage}, request.Hook)
	if err == nil && result.OK && primitive.Value.ID == "" {
		return ViewOutcome{}, fmt.Errorf("original caller omitted result view")
	}
	return ViewOutcome{Result: result, View: primitive.Value}, err
}
