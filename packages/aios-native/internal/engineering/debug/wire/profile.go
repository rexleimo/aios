package wire

import (
	"context"
	"fmt"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/instrument"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Handler struct {
	Store   *storage.Store
	Cleanup instrument.Config
	Invoke  func(string, ...d.Value) (d.Value, error)
}

func PublicCall(ctx context.Context, s *storage.Store, c instrument.Config, method string, args ...d.Value) (d.Value, error) {
	if method != "cleanupInstruments" {
		return s.Call(method, args...)
	}
	a := func(i int) d.Value {
		if i < len(args) {
			return args[i]
		}
		return d.U
	}
	record, e := s.GetInstrumentRecord(a(0))
	if e != nil {
		return d.U, e
	}
	return instrument.Cleanup(ctx, record, a(0), a(1), func() d.Value {
		if a(2).Kind == j.Undefined {
			return d.B(false)
		}
		return a(2)
	}(), c)
}
func (h Handler) Call(ctx context.Context, name string, args d.Value) (d.Value, error) {
	return d.Catch(func() d.Value {
		invoke := h.Invoke
		if invoke == nil {
			invoke = func(method string, values ...d.Value) (d.Value, error) {
				return PublicCall(ctx, h.Store, h.Cleanup, method, values...)
			}
		}
		call := func(method string, values ...d.Value) d.Value { v, e := invoke(method, values...); d.Must(e); return v }
		arg := func(k string) d.Value { return d.Property(args, k) }
		required := ""
		switch name {
		case "debug_hub.get_trace":
			required = "traceId"
		case "debug_hub.start_session":
			required = "objective"
		case "debug_hub.record_event":
			required = "message"
		case "debug_hub.get_session", "debug_hub.instrument", "debug_hub.cleanup_instruments":
			required = "sessionId"
		}
		if required != "" && !d.Required(args, required) {
			return d.Error("Missing required argument: " + required)
		}
		switch name {
		case "debug_hub.list_traces":
			return call("listTraces", d.Coalesce(arg("limit"), d.N(20)))
		case "debug_hub.get_trace":
			return call("getTrace", arg("traceId"))
		case "debug_hub.search_logs":
			q := d.Project(args, "keyword", "level", "since", "module", "traceId", "limit")
			q.Set("level", d.Level(q.Get("level")))
			q.Set("limit", d.Coalesce(q.Get("limit"), d.N(50)))
			return call("searchLogs", q)
		case "debug_hub.get_stats":
			return call("getStats")
		case "debug_hub.clear_logs":
			call("clearLogs", arg("olderThan"))
			return d.O(d.F("success", d.B(true)))
		case "debug_hub.start_session":
			return call("createSession", d.Project(args, "sessionId", "objective", "workspace", "agent", "tags"))
		case "debug_hub.record_event":
			input := d.Project(args, "sessionId", "runId", "hypothesisId", "kind", "level", "message", "payload", "trace", "source", "tags")
			input.Set("kind", d.Coalesce(d.Kind(input.Get("kind")), d.S("note")))
			input.Set("level", d.Coalesce(d.Level(input.Get("level")), d.S("info")))
			return call("recordEvent", input)
		case "debug_hub.get_session":
			return call("getSessionDetail", arg("sessionId"))
		case "debug_hub.timeline":
			return call("getTimeline", d.Project(args, "sessionId", "limit"))
		case "debug_hub.health":
			return call("getHealth")
		case "debug_hub.compact_context":
			return call("getCompactContext", d.Project(args, "sessionId", "limit"))
		case "debug_hub.instrument":
			files := arg("files")
			if files.Kind != j.Array || len(files.Items) == 0 {
				return d.Error("Missing required argument: files (non-empty array)")
			}
			for _, f := range files.Items {
				if !d.Required(f, "path") {
					return d.Error("Each file must have a non-empty path")
				}
			}
			return call("recordInstrument", arg("sessionId"), files)
		case "debug_hub.list_instruments":
			return call("listInstruments", arg("sessionId"))
		case "debug_hub.cleanup_instruments":
			return call("cleanupInstruments", arg("sessionId"), arg("workspace"), d.Coalesce(arg("dryRun"), d.B(false)))
		default:
			panic(fmt.Errorf("Unknown tool: %s", name))
		}
	})
}
