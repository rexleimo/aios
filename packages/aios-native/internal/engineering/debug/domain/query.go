package domain

import (
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func Search(rows []Value, q Value) Value {
	needle := ""
	if kw := q.Get("keyword"); kw.Kind == j.String {
		needle = strings.ToLower(kw.Text)
	}
	level := q.Get("level")
	since := q.Get("since")
	module := q.Get("module")
	traceID := q.Get("traceId")

	result := make([]Value, 0, len(rows))
	for _, v := range rows {
		if needle != "" && !strings.Contains(strings.ToLower(v.Get("message").Text), needle) {
			continue
		}
		if level.Truthy() && !Equal(v.Get("level"), level) {
			continue
		}
		if since.Truthy() && Number(v.Get("timestamp")) < Number(since) {
			continue
		}
		if module.Truthy() && !Equal(v.Get("source").Get("module"), module) {
			continue
		}
		if traceID.Truthy() && !Equal(v.Get("trace").Get("traceId"), traceID) {
			continue
		}
		result = append(result, v)
	}
	return Limit(result, Coalesce(q.Get("limit"), N(100)))
}

func Stats(logs, traces Value) Value {
	levels := O(F("debug", N(0)), F("info", N(0)), F("warn", N(0)), F("error", N(0)), F("fatal", N(0)))
	recent := []Value{}
	for _, row := range logs.Items {
		key := row.Get("level").JSString()
		if key != "__proto__" {
			levels.Set(key, N(levels.Get(key).JSNumber()+1))
		}
		if key == "error" || key == "fatal" {
			recent = append(recent, O(
				F("message", row.Get("message")),
				F("timestamp", row.Get("timestamp")),
				F("traceId", row.Get("trace").Get("traceId")),
			))
		}
	}
	return O(
		F("totalLogs", N(float64(len(logs.Items)))),
		F("totalTraces", N(float64(len(traces.Items)))),
		F("errorCount", N(levels.Get("error").Num+levels.Get("fatal").Num)),
		F("levelCounts", levels),
		F("recentErrors", Limit(recent, N(20))),
	)
}

func Timeline(events, logs Value, q Value) Value {
	rows := make([]Value, 0, len(events.Items)+len(logs.Items))
	sid := q.Get("sessionId")
	for _, v := range events.Items {
		if sid.Truthy() && !Equal(v.Get("sessionId"), sid) {
			continue
		}
		r := Project(v, "timestamp", "kind", "level", "message", "sessionId", "runId")
		r.Set("traceId", v.Get("trace").Get("traceId"))
		r.Set("spanId", v.Get("trace").Get("spanId"))
		r.Set("hypothesisId", v.Get("hypothesisId"))
		r.Set("payload", v.Get("payload"))
		rows = append(rows, r)
	}
	for _, v := range logs.Items {
		session := v.Get("tags").Get("sessionId")
		if sid.Truthy() && !Equal(session, sid) {
			continue
		}
		rows = append(rows, O(
			F("timestamp", v.Get("timestamp")),
			F("kind", S("log")),
			F("level", v.Get("level")),
			F("message", v.Get("message")),
			F("sessionId", session),
			F("traceId", v.Get("trace").Get("traceId")),
			F("spanId", v.Get("trace").Get("spanId")),
			F("payload", v.Get("data")),
		))
	}
	TimestampSort(rows)
	return Tail(rows, Coalesce(q.Get("limit"), N(100)))
}

func ValidLog(v Value) bool {
	return v.Kind == j.Object &&
		v.Get("id").Kind == j.String &&
		v.Get("timestamp").Kind == j.Number &&
		IsLevel(v.Get("level")) &&
		v.Get("message").Kind == j.String
}
