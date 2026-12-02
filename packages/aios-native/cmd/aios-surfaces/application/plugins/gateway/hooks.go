// Package gateway composes contributed declarations. Gateway consumers retain
// masking, routing, wire translation, retries, decisions and observer order.
package gateway

import (
	"context"
	"encoding/json"
	"sync"

	g "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests/graph"
)

type Hook struct{ ID, Source, Name string }
type Snapshot struct {
	Hooks           []Hook
	UsageCollectors []string
	Loaded          []string
	Failed          json.RawMessage
}
type Outcome struct {
	ID      string `json:"id"`
	Failed  bool   `json:"failed"`
	Reason  string `json:"reason,omitempty"`
	Applied bool   `json:"applied,omitempty"`
}
type RequestResult struct {
	Body       g.Graph       `json:"body"`
	Results    []Outcome     `json:"results"`
	Lifecycles []g.Lifecycle `json:"-"`
}
type Hooks struct {
	snapshot  Snapshot
	host      g.Host
	mu        sync.Mutex
	aggregate map[string]any
}

// ContributedGatewayHooks is explicit assembly. No CLI default constructs it:
// the original missing automatic assembly import continues to fail open/off.
func ContributedGatewayHooks(snapshot Snapshot, host g.Host) *Hooks {
	snapshot.Hooks = append([]Hook{}, snapshot.Hooks...)
	snapshot.UsageCollectors = append([]string{}, snapshot.UsageCollectors...)
	snapshot.Loaded = append([]string{}, snapshot.Loaded...)
	snapshot.Failed = append(json.RawMessage(nil), snapshot.Failed...)
	return &Hooks{snapshot: snapshot, host: host, aggregate: EmptyUsageAggregate()}
}
func (h *Hooks) Snapshot() Snapshot {
	return Snapshot{Hooks: append([]Hook{}, h.snapshot.Hooks...), UsageCollectors: append([]string{}, h.snapshot.UsageCollectors...), Loaded: append([]string{}, h.snapshot.Loaded...), Failed: append(json.RawMessage(nil), h.snapshot.Failed...)}
}

// Request receives one shared tagged [body,context] graph. Every invocation
// clones that complete array in the single guest owner. Native policy compares
// protected fields against original body, never against an earlier candidate.
func (h *Hooks) Request(ctx context.Context, arguments g.Graph) (RequestResult, error) {
	out := RequestResult{Results: []Outcome{}, Lifecycles: []g.Lifecycle{}}
	input, err := graph.Parse(arguments)
	if err != nil {
		return out, err
	}
	body, err := input.Index(0)
	if err != nil {
		return out, err
	}
	contextValue, err := input.Index(1)
	if err != nil {
		return out, err
	}
	current := body
	finish := func(err error) (RequestResult, error) {
		var encodeErr error
		out.Body, encodeErr = current.Bytes()
		if err == nil {
			err = encodeErr
		}
		return out, err
	}
	for _, hook := range h.snapshot.Hooks {
		if err = ctx.Err(); err != nil {
			return finish(err)
		}
		source, e := g.AdmitExternal(hook.ID, hook.Source)
		if e != nil {
			return finish(e)
		}
		name := hook.Name
		if name == "" {
			name = "onRequest"
		}
		args, e := graph.Pack(current, contextValue)
		if e != nil {
			return finish(e)
		}
		actual, e := h.host.Invoke(ctx, g.Request{Source: source, Hook: name, Arguments: args})
		out.Lifecycles = append(out.Lifecycles, actual.Lifecycle)
		if e != nil {
			return finish(e)
		}
		if !actual.OK {
			out.Results = append(out.Results, Outcome{ID: hook.ID, Failed: true, Reason: actual.Error})
			continue
		}
		candidate, e := graph.Parse(actual.Value)
		if e != nil {
			return finish(e)
		}
		if candidate.Tag() == "undefined" {
			out.Results = append(out.Results, Outcome{ID: hook.ID})
			continue
		}
		changed := false
		// Preserve .some short circuit: later fields are never inspected after a
		// mismatch, and stringify failures remain throws rather than fail-open.
		for _, field := range []string{"model", "stream", "tools", "tool_choice"} {
			left, e := candidate.Property(field)
			if e != nil {
				return finish(e)
			}
			right, e := body.Property(field)
			if e != nil {
				return finish(e)
			}
			pair, e := graph.Pack(left, right)
			if e != nil {
				return finish(e)
			}
			serialized, life, e := h.host.JSONElements(ctx, pair)
			out.Lifecycles = append(out.Lifecycles, life)
			if e != nil {
				return finish(e)
			}
			result, e := graph.Parse(serialized)
			if e != nil {
				return finish(e)
			}
			a, e := result.Index(0)
			if e != nil {
				return finish(e)
			}
			b, e := result.Index(1)
			if e != nil {
				return finish(e)
			}
			as, aString := a.String()
			bs, bString := b.String()
			if aString != bString || as != bs || (!aString && (a.Tag() != "undefined" || b.Tag() != "undefined")) {
				changed = true
				break
			}
		}
		if changed {
			out.Results = append(out.Results, Outcome{ID: hook.ID, Failed: true, Reason: "changed protected field"})
			continue
		}
		current = candidate
		out.Results = append(out.Results, Outcome{ID: hook.ID, Applied: true})
	}
	return finish(nil)
}

// Usage updates the sourced aggregate; onUsage declarations are collector IDs,
// not authorization to execute arbitrary collector hooks or affect a request.
func (h *Hooks) Usage(ctx context.Context, row any) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	next, err := AggregateUsageRow(h.aggregate, row)
	if err != nil {
		return nil, err
	}
	h.aggregate = next
	return detachedMap(next), nil
}
func (h *Hooks) Aggregate() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return detachedMap(h.aggregate)
}

func detachedMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	out := make(map[string]any, len(value))
	for k, v := range value {
		out[k] = detachedAny(v)
	}
	return out
}

func detachedAny(value any) any {
	switch x := value.(type) {
	case map[string]any:
		return detachedMap(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = detachedAny(item)
		}
		return out
	default:
		return value
	}
}
