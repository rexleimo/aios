package projection

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func (e Engine) now() string {
	if e.RecordedAt != "" {
		return e.RecordedAt
	}
	return p.Now()
}
func (e Engine) date() j.Value {
	return p.Object("schemaVersion", 1, "kind", "rex.api-date.v1", "value", e.now())
}

// Stored retains hosted advance+persist semantics; it never calls standalone
// submit/reconcile or interprets private Rex persistence records.
func (e Engine) Stored(ctx context.Context, kind string, options j.Value) (j.Value, error) {
	if kind == "start" {
		id := p.Default(options.Get("activationId"), lease.Token())
		options.Set("activationId", id)
		key := p.S(p.Or(options.Get("workItemKey"), "activation:"+id.JSString()))
		return e.start(ctx, options.Get("decision"), p.Default(options.Get("request"), nil), key, options)
	}
	return e.locked(ctx, func() (j.Value, error) {
		var presented j.Value
		if kind == "find" || kind == "continue" {
			key := p.Trim(p.Or(options.Get("workItemKey"), ""))
			if key == "" {
				return p.Of(nil), nil
			}
			v, found, err := e.Lookup(ctx, key)
			if err != nil {
				return j.Value{}, err
			}
			if !found || p.S(v.Get("workflow").Get("status")) != "active" || !v.Get("command").Truthy() || p.S(v.Get("workflow").Get("currentActivation").Get("status")) == "completed" {
				return p.Of(nil), nil
			}
			presented = v
		} else {
			var err error
			presented, err = e.Call(ctx, "workflow.find", p.Object("activationId", options.Get("activationId")))
			if err != nil {
				return j.Value{}, err
			}
		}
		if kind == "read" || kind == "find" {
			return e.project(presented, p.Of(nil))
		}
		if kind == "continue" {
			return p.Object("decision", nil, "activation", presented.Get("workflow").Get("currentActivation"), "command", presented.Get("command"), "promotion", p.Or(presented.Get("workflow").Get("promotion"), nil), "workflow", presented.Get("workflow")), nil
		}
		command := presented.Get("command")
		if options.Get("expectedCommand").Truthy() && !p.Equal(options.Get("expectedCommand"), command) {
			return j.Value{}, fmt.Errorf("Provider command does not match stored activation command")
		}
		if kind == "manual" {
			if !command.Get("executionToken").Truthy() || p.S(command.Get("executionToken")) != p.S(p.Or(options.Get("commandToken"), "")) {
				return j.Value{}, fmt.Errorf("rex capability evidence requires the current Command token")
			}
			if p.S(command.Get("provider").Get("kind")) == "agent" {
				return j.Value{}, fmt.Errorf("Agent Provider evidence requires a validated native Handoff")
			}
			return e.accept(ctx, presented, command, options)
		}
		if kind != "advance" {
			return j.Value{}, fmt.Errorf("unknown stored capability operation: %s", kind)
		}
		opts := j.Obj()
		for _, key := range []string{"testabilityDecision", "requirementsDecision"} {
			if p.Has(options, key) {
				opts.Set(key, options.Get(key))
			}
		}
		payload := p.Object("evidence", p.Default(options.Get("evidence"), j.Arr()))
		journal, err := e.commit(ctx, presented, command, payload, p.Default(options.Get("artifacts"), nil), opts, "store")
		if err != nil {
			return j.Value{}, err
		}
		return e.publish(journal)
	})
}
