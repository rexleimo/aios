package plan

import (
	"context"
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Store interface {
	Read() Value
	WithWriter(context.Context, func() error) error
	Start(Value) (Value, error)
	Open(Value) (Value, bool, bool, error)
	Status(string, string, bool) (Value, error)
	Task(string, Value) (Value, error)
	Evidence(string, string) (Value, error)
	WriteReview(string) (Value, error)
}

func Command(ctx context.Context, store Store, kind string, options Value) (Value, error) {
	switch kind {
	case "status":
		if options.Get("status").Truthy() || options.Get("note").Truthy() || options.Get("force").Truthy() {
			return Value{}, fmt.Errorf("plan status is read-only; use: aios plan set-status --status <active|approved|executing|done|blocked> [--note <text>] [--force]")
		}
		v := store.Read()
		if v.Nullish() {
			return Object("active", nil), nil
		}
		return v, nil
	case "gate", "check-done":
		v := store.Read()
		if v.Nullish() {
			return v, fmt.Errorf("no active plan")
		}
		gate := Gate(v)
		return Object("ok", gate.Get("ok"), "reasons", gate.Get("reasons"), "progress", Progress(v), "status", v.Get("status")), nil
	case "show", "review":
		v := store.Read()
		if v.Nullish() {
			return Object("ok", false, "plan", nil, "text", "No active plan.\n", "htmlPath", nil), nil
		}
		htmlPath := Of(nil)
		if options.Get("html").Truthy() || Includes("html|both", S(options.Get("format"))) {
			var err error
			htmlPath, err = store.WriteReview(HTML(v))
			if err != nil {
				return Value{}, err
			}
		}
		return Object("ok", true, "progress", Progress(v), "gate", Gate(v), "htmlPath", htmlPath, "plan", v, "text", ShowText(v)), nil
	}
	if !Includes("start|set-status|task|add-evidence", kind) {
		return Value{}, fmt.Errorf("unknown plan subcommand: %s", kind)
	}
	if kind == "start" {
		if err := ValidateStartCommand(options); err != nil {
			return Value{}, err
		}
	}
	var result Value
	var err error
	err = store.WithWriter(ctx, func() error {
		switch kind {
		case "start":
			title := j.First(options.Get("title"), options.Get("task"), options.Get("objective"))
			if !title.Truthy() {
				return fmt.Errorf("plan start requires --title or --task")
			}
			client := S(Or(options.Get("client"), "cli"))
			if client == "all" {
				client = "cli"
			}
			params := Object("title", title, "objective", j.First(options.Get("objective"), options.Get("task"), title), "client", client, "sessionId", Or(options.Get("sessionId"), ""), "source", Or(options.Get("source"), "aios plan start"))
			if options.Get("workItem").Kind == j.String {
				params.Set("workItemId", options.Get("workItem"))
				var created, recovered bool
				result, created, recovered, err = store.Open(params)
				if err == nil {
					result.Set("ledger", Object("created", created, "recovered", recovered))
				}
			} else {
				result, err = store.Start(params)
			}
		case "set-status":
			status := S(options.Get("status"))
			if status == "" {
				return fmt.Errorf("plan set-status requires --status")
			}
			result, err = store.Status(status, S(options.Get("note")), options.Get("force").Truthy())
		case "task":
			id := S(j.First(options.Get("taskId"), options.Get("title")))
			if id == "" {
				return fmt.Errorf("plan task requires task id (first arg or --task-id)")
			}
			params := j.Obj()
			for _, key := range []string{"status", "acceptance", "targets", "allowedWrites", "contextRequirements"} {
				if Has(options, key) {
					params.Set(key, options.Get(key))
				}
			}
			if options.Get("taskTitle").Truthy() {
				params.Set("title", options.Get("taskTitle"))
			}
			if len(params.Keys()) == 0 {
				return fmt.Errorf("plan task requires --status, --title/--acceptance, context declarations, --propose-context, or --confirm-context-candidates")
			}
			var state Value
			state, err = store.Task(id, params)
			result = Object("state", state, "progress", Progress(state))
		case "add-evidence":
			value := S(j.First(options.Get("value"), options.Get("task")))
			if value == "" {
				return fmt.Errorf("plan add-evidence requires --value (or --task as value)")
			}
			result, err = store.Evidence(S(Or(options.Get("kind"), "note")), value)
		}
		return err
	})
	return result, err
}
