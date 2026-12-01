package reporting

import (
	"fmt"
	"math"
	"sort"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// These keys define display order. The renderer does not grant these capabilities.
var capabilityKeys = []string{"read", "write", "network", "browser", "sideEffect"}

func level(value j.Value) string {
	switch normalized := text16.RootLower(trim(value)); normalized {
	case "yes", "no", "unknown":
		return normalized
	}
	return "unknown"
}
func capabilities(raw j.Value) []string {
	if !object(raw) {
		return nil
	}
	type row struct {
		id, label, count string
		levels           map[string]string
		notes            []string
	}
	rows := []row{}
	for _, entry := range list(raw.Get("executors")) {
		id := trim(entry.Get("id"))
		if id == "" {
			continue
		}
		label := trim(entry.Get("label"))
		if label == "" {
			label = id
		}
		r := row{id: id, label: label, count: integer(entry.Get("jobCount"), 0), levels: map[string]string{}, notes: []string{}}
		for _, key := range capabilityKeys {
			r.levels[key] = level(entry.Get("capabilities").Get(key))
		}
		for _, note := range list(entry.Get("notes")) {
			if value := trim(note); value != "" {
				r.notes = append(r.notes, value)
			}
		}
		rows = append(rows, r)
	}
	summary := []string{}
	for _, key := range capabilityKeys {
		value := level(raw.Get("summary").Get(key))
		if len(rows) > 0 {
			value = "no"
			for _, r := range rows {
				next := r.levels[key]
				if next == "yes" {
					value = "yes"
					break
				}
				if next == "unknown" {
					value = "unknown"
				}
			}
		}
		summary = append(summary, key+"="+value)
	}
	mode, runtime := trim(raw.Get("executionMode")), trim(raw.Get("runtimeId"))
	if mode == "" {
		mode = "none"
	}
	if runtime == "" {
		runtime = "(none)"
	}
	lines := []string{"Executor Capability Manifest:", "- mode=" + mode + " runtime=" + runtime, "- summary " + strings.Join(summary, " ")}
	if len(rows) == 0 {
		lines = append(lines, "- (no executors)")
	} else {
		for _, r := range rows {
			bits := []string{}
			for _, key := range capabilityKeys {
				bits = append(bits, key+"="+r.levels[key])
			}
			lines = append(lines, "- "+r.id+" jobs="+r.count+" "+strings.Join(bits, " "))
			for _, note := range r.notes {
				lines = append(lines, "  - note="+note)
			}
		}
	}
	return append(lines, "")
}
func workStatus(value j.Value) string {
	switch text16.RootLower(text16.TrimSpace(j.First(value, j.Str("")).JSString())) {
	case "done", "completed", "simulated":
		return "done"
	case "running":
		return "running"
	case "blocked", "needs-input":
		return "blocked"
	default:
		return "queued"
	}
}
func sortedCounts(counts map[string]int) string {
	keys := []string{}
	for key := range counts {
		keys = append(keys, key)
	}
	c := collate.New(language.AmericanEnglish)
	sort.SliceStable(keys, func(a, b int) bool {
		if counts[keys[a]] != counts[keys[b]] {
			return counts[keys[a]] > counts[keys[b]]
		}
		return c.CompareString(keys[a], keys[b]) < 0
	})
	out := []string{}
	for _, key := range keys {
		out = append(out, key+"="+fmt.Sprint(counts[key]))
	}
	return strings.Join(out, ", ")
}
func telemetry(value j.Value) []string {
	if !object(value) {
		return nil
	}
	items := list(value.Get("items"))
	totals := map[string]int{"total": len(items), "queued": 0, "running": 0, "blocked": 0, "done": 0}
	for _, item := range items {
		totals[workStatus(item.Get("status"))]++
	}
	count := func(key string) string {
		if object(value.Get("totals")) {
			fallback := 0.0
			if key == "total" {
				fallback = float64(len(items))
			}
			return integer(value.Get("totals").Get(key), fallback)
		}
		return fmt.Sprint(totals[key])
	}
	schema := "1"
	if v := value.Get("schemaVersion"); finite(v) {
		schema = j.Num(math.Floor(v.Num)).JSString()
	}
	lines := []string{"Work-Item Telemetry:", "- schemaVersion=" + schema, "- totals total=" + count("total") + " queued=" + count("queued") + " running=" + count("running") + " blocked=" + count("blocked") + " done=" + count("done")}
	byType := map[string][2]int{}
	failures, retries := map[string]int{}, map[string]int{}
	for _, item := range items {
		kind := text16.TrimSpace(or(item.Get("itemType"), "unknown"))
		if kind == "" {
			kind = "unknown"
		}
		state := workStatus(item.Get("status"))
		counts := byType[kind]
		counts[0]++
		if state == "blocked" {
			counts[1]++
		}
		byType[kind] = counts
		failure := text16.TrimSpace(or(item.Get("failureClass"), "none"))
		if state == "blocked" && failure != "" && failure != "none" {
			failures[failure]++
		}
		retry := text16.TrimSpace(or(item.Get("retryClass"), "none"))
		if retry != "" && retry != "none" {
			retries[retry]++
		}
	}
	if len(items) > 0 {
		keys := []string{}
		for key := range byType {
			keys = append(keys, key)
		}
		c := collate.New(language.AmericanEnglish)
		sort.SliceStable(keys, func(a, b int) bool { return c.CompareString(keys[a], keys[b]) < 0 })
		bits := []string{}
		for _, key := range keys {
			counts := byType[key]
			bits = append(bits, key+"="+fmt.Sprint(counts[1])+"/"+fmt.Sprint(counts[0]))
		}
		lines = append(lines, "- blockedByType "+strings.Join(bits, ", "))
	}
	if len(failures) > 0 {
		lines = append(lines, "- failureClasses "+sortedCounts(failures))
	}
	if len(retries) > 0 {
		lines = append(lines, "- retryClasses "+sortedCounts(retries))
	}
	return append(lines, "")
}
func insights(value j.Value) []string {
	if !object(value) {
		return nil
	}
	runtime := value.Get("runtime")
	if !object(runtime) {
		runtime = j.Obj()
	}
	lines := []string{"Dispatch Insights:", "- status=" + or(value.Get("status"), "attention") + " score=" + integer(value.Get("score"), 0), "- runtime=" + or(runtime.Get("id"), "unknown") + " executionMode=" + or(runtime.Get("executionMode"), "none") + " mode=" + or(runtime.Get("mode"), "none")}
	signals := list(value.Get("signals"))
	if len(signals) == 0 {
		lines = append(lines, "- signals=(none)")
	} else {
		for _, signal := range signals {
			count, evidence := "", ""
			if finite(signal.Get("count")) {
				count = " count=" + integer(signal.Get("count"), 0)
			}
			if signal.Get("evidence").Truthy() {
				evidence = " evidence=" + val(signal.Get("evidence"))
			}
			lines = append(lines, "- signal "+or(signal.Get("severity"), "info")+" "+or(signal.Get("id"), "unknown")+count+": "+or(signal.Get("message"), "")+evidence)
		}
	}
	for _, action := range list(value.Get("suggestedActions")) {
		command := ""
		if action.Get("command").Truthy() {
			command = " command=" + val(action.Get("command"))
		}
		lines = append(lines, "- action "+or(action.Get("id"), "unknown")+": "+or(action.Get("label"), "")+command)
	}
	return append(lines, "")
}
