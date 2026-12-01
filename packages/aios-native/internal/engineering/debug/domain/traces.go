package domain

func Materialize(rows []Value, id Value) Value {
	logs := []Value{}
	for _, r := range rows {
		if Equal(Optional(Property(r, "trace"), "traceId"), id) {
			logs = append(logs, r)
		}
	}
	TimestampSort(logs)
	if len(logs) == 0 {
		return U
	}
	spans := map[string]Value{}
	first, last, parents := map[string]Value{}, map[string]Value{}, map[string]Value{}
	order := []string{}
	severity := func(v Value) float64 {
		return O(F("debug", N(0)), F("info", N(1)), F("warn", N(2)), F("error", N(3)), F("fatal", N(4))).Get(v.JSString()).JSNumber()
	}
	for _, r := range logs {
		trace := Property(r, "trace")
		sid := Optional(trace, "spanId")
		if !sid.Truthy() {
			continue
		}
		key := sid.JSString()
		span, ok := spans[key]
		if !ok {
			span = O(F("spanId", sid), F("message", Property(r, "message")), F("level", Property(r, "level")))
			order = append(order, key)
			first[key] = Property(r, "timestamp")
			parents[key] = Optional(trace, "parentSpanId")
		} else if severity(Property(r, "level")) > severity(span.Get("level")) {
			span.Set("level", Property(r, "level"))
		}
		last[key] = Property(r, "timestamp")
		spans[key] = span
	}
	for _, key := range order {
		span := spans[key]
		if Less(first[key], last[key]) {
			span.Set("duration", N(Number(last[key])-Number(first[key])))
		}
		spans[key] = span
	}
	children := map[string][]string{}
	for _, key := range order {
		parent := parents[key]
		if parent.Truthy() {
			if _, ok := spans[parent.JSString()]; ok {
				children[parent.JSString()] = append(children[parent.JSString()], key)
			}
		}
	}
	var tree func(string, map[string]bool) Value
	tree = func(key string, seen map[string]bool) Value {
		if seen[key] {
			panicError("Converting circular structure to JSON")
		}
		next := map[string]bool{}
		for k, v := range seen {
			next[k] = v
		}
		next[key] = true
		r := spans[key]
		if len(children[key]) > 0 {
			kids := []Value{}
			for _, k := range children[key] {
				kids = append(kids, tree(k, next))
			}
			r.Set("children", A(kids...))
		}
		return r
	}
	root := logs[0]
	for _, r := range logs {
		if !Optional(Property(r, "trace"), "parentSpanId").Truthy() {
			root = r
			break
		}
	}
	sid := Optional(Property(root, "trace"), "spanId")
	span := O(F("spanId", Coalesce(sid, S("unknown"))), F("message", Property(root, "message")), F("level", Property(root, "level")))
	if sid.Truthy() {
		if _, ok := spans[sid.JSString()]; ok {
			span = tree(sid.JSString(), map[string]bool{})
		}
	}
	tags := O()
	errors := 0
	for _, r := range logs {
		for _, k := range Coalesce(Property(r, "tags"), O()).Keys() {
			tags.Set(k, Property(r, "tags").Get(k))
		}
		l := Property(r, "level").JSString()
		if l == "error" || l == "fatal" {
			errors++
		}
	}
	start, end := Property(logs[0], "timestamp"), Property(logs[len(logs)-1], "timestamp")
	result := O(F("traceId", id), F("startTime", start), F("endTime", end), F("duration", N(Number(end)-Number(start))), F("spanCount", N(float64(len(spans)))), F("errorCount", N(float64(errors))), F("rootSpan", span))
	if len(tags.Keys()) > 0 {
		result.Set("tags", tags)
	}
	return result
}
