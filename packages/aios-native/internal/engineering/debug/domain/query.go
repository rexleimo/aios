package domain

import j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"

func Search(rows []Value, q Value) Value {
	kw := q.Get("keyword")
	needle := ""
	if !kw.Nullish() {
		// Preserve the source optional-call expression in Node 24's TypeError.
		needle = Lower(kw, "query.keyword?")
	}
	result := []Value{}
	for _, v := range rows {
		if needle != "" && !contains(Lower(Property(v, "message"), "entry.message"), needle) {
			continue
		}
		if q.Get("level").Truthy() && !Equal(Property(v, "level"), q.Get("level")) {
			continue
		}
		if q.Get("since").Truthy() && Less(Property(v, "timestamp"), q.Get("since")) {
			continue
		}
		if q.Get("module").Truthy() && !Equal(Optional(Property(v, "source"), "module"), q.Get("module")) {
			continue
		}
		if q.Get("traceId").Truthy() && !Equal(Optional(Property(v, "trace"), "traceId"), q.Get("traceId")) {
			continue
		}
		result = append(result, v)
	}
	return Limit(result, Coalesce(q.Get("limit"), N(100)))
}
func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
func Stats(logs, traces Value) Value {
	levels := O(F("debug", N(0)), F("info", N(0)), F("warn", N(0)), F("error", N(0)), F("fatal", N(0)))
	recent := []Value{}
	for _, row := range logs.Items {
		level := Property(row, "level")
		key := level.JSString()
		if key != "__proto__" {
			levels.Set(key, N(levels.Get(key).JSNumber()+1))
		}
		if key == "error" || key == "fatal" {
			recent = append(recent, O(F("message", Property(row, "message")), F("timestamp", Property(row, "timestamp")), F("traceId", Optional(Property(row, "trace"), "traceId"))))
		}
	}
	return O(F("totalLogs", N(float64(len(logs.Items)))), F("totalTraces", N(float64(len(traces.Items)))), F("errorCount", N(levels.Get("error").Num+levels.Get("fatal").Num)), F("levelCounts", levels), F("recentErrors", Limit(recent, N(20))))
}
func Timeline(events, logs Value, q Value) Value {
	rows := []Value{}
	sid := q.Get("sessionId")
	for _, v := range events.Items {
		if sid.Truthy() && !Equal(Property(v, "sessionId"), sid) {
			continue
		}
		r := Project(v, "timestamp", "kind", "level", "message", "sessionId", "runId")
		r.Set("traceId", Optional(Property(v, "trace"), "traceId"))
		r.Set("spanId", Optional(Property(v, "trace"), "spanId"))
		r.Set("hypothesisId", Property(v, "hypothesisId"))
		r.Set("payload", Property(v, "payload"))
		rows = append(rows, r)
	}
	for _, v := range logs.Items {
		session := Optional(Property(v, "tags"), "sessionId")
		if sid.Truthy() && !Equal(session, sid) {
			continue
		}
		rows = append(rows, O(F("timestamp", Property(v, "timestamp")), F("kind", S("log")), F("level", Property(v, "level")), F("message", Property(v, "message")), F("sessionId", session), F("traceId", Optional(Property(v, "trace"), "traceId")), F("spanId", Optional(Property(v, "trace"), "spanId")), F("payload", Property(v, "data"))))
	}
	TimestampSort(rows)
	return Tail(rows, Coalesce(q.Get("limit"), N(100)))
}
func ValidLog(v Value) bool {
	return v.Truthy() && (v.Kind == j.Object || v.Kind == j.Array) && v.Get("id").Kind == j.String && v.Get("timestamp").Kind == j.Number && IsLevel(v.Get("level")) && v.Get("message").Kind == j.String
}
