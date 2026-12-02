package domain

import "errors"

func levelSeverity(v Value) int {
	switch v.Text {
	case "debug":
		return 0
	case "info":
		return 1
	case "warn":
		return 2
	case "error":
		return 3
	case "fatal":
		return 4
	default:
		return -1
	}
}

func Materialize(rows []Value, id Value) (Value, error) {
	logs := []Value{}
	for _, r := range rows {
		if Equal(r.Get("trace").Get("traceId"), id) {
			logs = append(logs, r)
		}
	}
	TimestampSort(logs)
	if len(logs) == 0 {
		return U, nil
	}

	spans := map[string]Value{}
	first, last, parents := map[string]Value{}, map[string]Value{}, map[string]Value{}
	order := []string{}
	for _, r := range logs {
		trace := r.Get("trace")
		sid := trace.Get("spanId")
		if !sid.Truthy() {
			continue
		}
		key := sid.StringValue()
		span, ok := spans[key]
		if !ok {
			span = O(F("spanId", sid), F("message", r.Get("message")), F("level", r.Get("level")))
			order = append(order, key)
			first[key] = r.Get("timestamp")
			parents[key] = trace.Get("parentSpanId")
		} else if levelSeverity(r.Get("level")) > levelSeverity(span.Get("level")) {
			span.Set("level", r.Get("level"))
		}
		last[key] = r.Get("timestamp")
		spans[key] = span
	}
	for _, key := range order {
		span := spans[key]
		if Number(first[key]) < Number(last[key]) {
			span.Set("duration", N(Number(last[key])-Number(first[key])))
		}
		spans[key] = span
	}

	children := map[string][]string{}
	for _, key := range order {
		parent := parents[key]
		if parent.Truthy() {
			if _, ok := spans[parent.StringValue()]; ok {
				children[parent.StringValue()] = append(children[parent.StringValue()], key)
			}
		}
	}

	var buildTree func(string, map[string]bool) (Value, error)
	buildTree = func(key string, seen map[string]bool) (Value, error) {
		if seen[key] {
			return U, errors.New("circular span parent reference in trace")
		}
		next := make(map[string]bool, len(seen)+1)
		for k, v := range seen {
			next[k] = v
		}
		next[key] = true
		r := spans[key]
		if len(children[key]) > 0 {
			kids := make([]Value, 0, len(children[key]))
			for _, k := range children[key] {
				kid, err := buildTree(k, next)
				if err != nil {
					return U, err
				}
				kids = append(kids, kid)
			}
			r.Set("children", A(kids...))
		}
		return r, nil
	}

	root := logs[0]
	for _, r := range logs {
		if !r.Get("trace").Get("parentSpanId").Truthy() {
			root = r
			break
		}
	}
	sid := root.Get("trace").Get("spanId")
	span := O(F("spanId", Coalesce(sid, S("unknown"))), F("message", root.Get("message")), F("level", root.Get("level")))
	if sid.Truthy() {
		if _, ok := spans[sid.StringValue()]; ok {
			var err error
			span, err = buildTree(sid.StringValue(), map[string]bool{})
			if err != nil {
				return U, err
			}
		}
	}

	tags := O()
	errorCount := 0
	for _, r := range logs {
		rowTags := r.Get("tags")
		for _, k := range rowTags.Keys() {
			tags.Set(k, rowTags.Get(k))
		}
		if l := r.Get("level").Text; l == "error" || l == "fatal" {
			errorCount++
		}
	}

	start, end := logs[0].Get("timestamp"), logs[len(logs)-1].Get("timestamp")
	result := O(
		F("traceId", id),
		F("startTime", start),
		F("endTime", end),
		F("duration", N(Number(end)-Number(start))),
		F("spanCount", N(float64(len(spans)))),
		F("errorCount", N(float64(errorCount))),
		F("rootSpan", span),
	)
	if len(tags.Keys()) > 0 {
		result.Set("tags", tags)
	}
	return result, nil
}
