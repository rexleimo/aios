package gateway

import (
	"context"
	"fmt"

	g "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
)

type CallerRequestResult struct {
	Body    g.View    `json:"body"`
	Results []Outcome `json:"results"`
	// Retained contains newly created views. The transport must release them
	// after its final clone/JSON boundary, including rejected candidates.
	Retained []g.View `json:"retained"`
}

// RequestViews retains caller identity and getter behavior. Source evaluation
// precedes argument cloning; each protected comparison reads candidate then
// original, stringifies each immediately, and stops on the first mismatch.
func (h *Hooks) RequestViews(ctx context.Context, body, contextValue g.View) (CallerRequestResult, error) {
	out := CallerRequestResult{Body: body, Results: []Outcome{}, Retained: []g.View{}}
	if h.host.Caller == nil {
		return out, fmt.Errorf("original caller interpreter unavailable")
	}
	for _, hook := range h.snapshot.Hooks {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		source, err := g.AdmitExternal(hook.ID, hook.Source)
		if err != nil {
			return out, err
		}
		name := hook.Name
		if name == "" {
			name = "onRequest"
		}
		actual, err := h.host.InvokeView(ctx, g.ViewRequest{Source: source, Hook: name, Arguments: []g.View{out.Body, contextValue}})
		if err != nil {
			return out, err
		}
		if !actual.OK {
			out.Results = append(out.Results, Outcome{ID: hook.ID, Failed: true, Reason: actual.Error})
			continue
		}
		if actual.View.ID != "" {
			out.Retained = append(out.Retained, actual.View)
		}
		if actual.View.Kind == "undefined" {
			out.Results = append(out.Results, Outcome{ID: hook.ID})
			continue
		}
		changed := false
		for _, key := range []string{"model", "stream", "tools", "tool_choice"} {
			left, err := h.host.Caller.ExecuteView(ctx, g.ViewPrimitiveRequest{Operation: "property-json", View: actual.View, Key: key})
			if err != nil {
				return out, err
			}
			right, err := h.host.Caller.ExecuteView(ctx, g.ViewPrimitiveRequest{Operation: "property-json", View: body, Key: key})
			if err != nil {
				return out, err
			}
			if left.Phase != "complete" || right.Phase != "complete" {
				return out, fmt.Errorf("original caller property JSON primitive did not complete")
			}
			if left.Defined != right.Defined || left.Text != right.Text {
				changed = true
				break
			}
		}
		if changed {
			out.Results = append(out.Results, Outcome{ID: hook.ID, Failed: true, Reason: "changed protected field"})
			continue
		}
		out.Body = actual.View
		out.Results = append(out.Results, Outcome{ID: hook.ID, Applied: true})
	}
	return out, nil
}
