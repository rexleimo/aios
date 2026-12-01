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
}

func (h Handler) Call(ctx context.Context, name string, args d.Value) (d.Value, error) {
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
		return d.Error("Missing required argument: " + required), nil
	}

	switch name {
	case "debug_hub.list_traces":
		return h.Store.ListTraces(d.Coalesce(args.Get("limit"), d.N(20)))
	case "debug_hub.get_trace":
		return h.Store.GetTrace(args.Get("traceId"))
	case "debug_hub.search_logs":
		q := d.Project(args, "keyword", "level", "since", "module", "traceId", "limit")
		q.Set("level", d.Level(q.Get("level")))
		q.Set("limit", d.Coalesce(q.Get("limit"), d.N(50)))
		return h.Store.SearchLogs(q)
	case "debug_hub.get_stats":
		return h.Store.GetStats()
	case "debug_hub.clear_logs":
		if _, err := h.Store.ClearLogs(args.Get("olderThan")); err != nil {
			return d.U, err
		}
		return d.O(d.F("success", d.B(true))), nil
	case "debug_hub.start_session":
		return h.Store.CreateSession(d.Project(args, "sessionId", "objective", "workspace", "agent", "tags"))
	case "debug_hub.record_event":
		input := d.Project(args, "sessionId", "runId", "hypothesisId", "kind", "level", "message", "payload", "trace", "source", "tags")
		input.Set("kind", d.Coalesce(d.Kind(input.Get("kind")), d.S("note")))
		input.Set("level", d.Coalesce(d.Level(input.Get("level")), d.S("info")))
		return h.Store.RecordEvent(input)
	case "debug_hub.get_session":
		return h.Store.GetSessionDetail(args.Get("sessionId"))
	case "debug_hub.timeline":
		return h.Store.GetTimeline(d.Project(args, "sessionId", "limit"))
	case "debug_hub.health":
		return h.Store.GetHealth()
	case "debug_hub.compact_context":
		return h.Store.GetCompactContext(d.Project(args, "sessionId", "limit"))
	case "debug_hub.instrument":
		files := args.Get("files")
		if files.Kind != j.Array || len(files.Items) == 0 {
			return d.Error("Missing required argument: files (non-empty array)"), nil
		}
		for _, f := range files.Items {
			if !d.Required(f, "path") {
				return d.Error("Each file must have a non-empty path"), nil
			}
		}
		return h.Store.RecordInstrument(args.Get("sessionId"), files)
	case "debug_hub.list_instruments":
		return h.Store.ListInstruments(args.Get("sessionId"))
	case "debug_hub.cleanup_instruments":
		sid := args.Get("sessionId")
		record, err := h.Store.GetInstrumentRecord(sid)
		if err != nil {
			return d.U, err
		}
		return instrument.Cleanup(ctx, record, sid, args.Get("workspace"), d.Coalesce(args.Get("dryRun"), d.B(false)), h.Cleanup)
	default:
		return d.U, fmt.Errorf("Unknown tool: %s", name)
	}
}
