package interception

import (
	"math"
	"strconv"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type request struct {
	kind, host, session                  string
	cwd, payload, capabilities, metadata p.Value
}
type output struct {
	raw, stdout, stderr, command, tool string
	exit                               float64
}

func normalize(v p.Value) (request, error) {
	if e := p.RequireObject(v); e != nil {
		return request{}, e
	}
	r := request{
		kind:    strings.TrimSpace(p.First(v.Get("kind"), p.Str("")).String()),
		host:    strings.TrimSpace(p.First(v.Get("host"), p.Str("")).String()),
		session: strings.TrimSpace(p.First(v.Get("sessionId"), p.Str("default")).String()),
		cwd:     p.First(v.Get("cwd"), p.Str("")), payload: p.Coalesce(v.Get("payload"), p.Obj()),
		capabilities: p.Coalesce(v.Get("capabilities"), p.Obj()), metadata: p.Coalesce(v.Get("metadata"), p.Obj()),
	}
	if r.host == "" {
		r.host = "unknown"
	}
	if r.session == "" {
		r.session = "default"
	}
	if r.kind == "" {
		return r, errKindRequired
	}
	return r, nil
}
func normalizeOutput(payload p.Value) (output, error) {
	stdout := stringifyOutput(p.Coalesce(payload.Get("stdout"), payload.Get("output"), payload.Get("result"), p.Str("")))
	stderr := stringifyOutput(p.Coalesce(payload.Get("stderr"), p.Str("")))
	raw := stdout
	if stderr != "" {
		if stdout != "" {
			raw += "\n"
		}
		raw += stderr
	}
	return output{raw: raw, stdout: stdout, stderr: stderr,
		exit:    exitCode(p.Coalesce(payload.Get("exitCode"), payload.Get("exit_code"), payload.Get("status"))),
		command: p.First(payload.Get("command"), p.Str("")).String(), tool: p.First(payload.Get("toolName"), p.Str("")).String()}, nil
}
func stringifyOutput(v p.Value) string {
	if v.Nullish() {
		return ""
	}
	if v.Kind == p.StringKind {
		return v.Text
	}
	b, e := p.Stringify(v, 2)
	if e != nil {
		return v.String()
	}
	return string(b)
}
func exitCode(v p.Value) float64 {
	if v.Nullish() || v.Kind == p.StringKind && v.Text == "" {
		return 0
	}
	if v.Kind == p.NumberKind && !math.IsInf(v.Num, 0) && !math.IsNaN(v.Num) {
		return v.Num
	}
	s := strings.TrimSpace(v.String())
	end := 0
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		end++
	}
	start := end
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if start == end {
		return 0
	}
	n, _ := strconv.ParseFloat(s[:end], 64)
	if math.IsInf(n, 0) || math.IsNaN(n) {
		return 0
	}
	return n
}
func defaults() p.Value {
	return p.Obj(p.Field("minRawBytes", p.Num(2048)), p.Field("maxSummaryLines", p.Num(8)), p.Field("maxKeyLines", p.Num(12)), p.Field("maxErrorLines", p.Num(8)))
}
func thresholds(v p.Value) p.Value {
	d := defaults()
	for _, k := range v.Keys() {
		d.Set(k, v.Get(k))
	}
	return d
}
func source(kind string) string {
	if strings.HasPrefix(kind, "agent.") {
		return "agent"
	}
	if strings.HasPrefix(kind, "mcp.") {
		return "mcp"
	}
	return kind
}
func event(kind string) string { return strings.TrimPrefix(kind, "agent.") }
func stringsValue(values []string) p.Value {
	v := p.Arr()
	for _, s := range values {
		v.Items = append(v.Items, p.Str(s))
	}
	return v
}
