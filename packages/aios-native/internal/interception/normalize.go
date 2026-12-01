package interception

import (
	"math"
	"strconv"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type request struct {
	kind, host, session                  string
	cwd, payload, capabilities, metadata j.Value
}
type output struct {
	raw, stdout, stderr, command, tool string
	exit                               float64
}

func normalize(v j.Value) (request, error) {
	if e := v.RequireObject(); e != nil {
		return request{}, e
	}
	for _, value := range []j.Value{j.First(v.Get("kind"), j.Str("")), j.First(v.Get("host"), j.Str("")), j.First(v.Get("sessionId"), j.Str("default"))} {
		if err := value.CheckCoercion(); err != nil {
			return request{}, err
		}
	}
	r := request{
		kind:    j.Trim(j.First(v.Get("kind"), j.Str("")).JSString()),
		host:    j.Trim(j.First(v.Get("host"), j.Str("")).JSString()),
		session: j.Trim(j.First(v.Get("sessionId"), j.Str("default")).JSString()),
		cwd:     j.First(v.Get("cwd"), j.Str("")), payload: j.Coalesce(v.Get("payload"), j.Obj()),
		capabilities: j.Coalesce(v.Get("capabilities"), j.Obj()), metadata: j.Coalesce(v.Get("metadata"), j.Obj()),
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
func normalizeOutput(p j.Value) (output, error) {
	status := j.Coalesce(p.Get("exitCode"), p.Get("exit_code"), p.Get("status"))
	for _, value := range []j.Value{status, j.First(p.Get("command"), j.Str("")), j.First(p.Get("toolName"), j.Str(""))} {
		if err := value.CheckCoercion(); err != nil {
			return output{}, err
		}
	}
	stdout := stringifyOutput(j.Coalesce(p.Get("stdout"), p.Get("output"), p.Get("result"), j.Str("")))
	stderr := stringifyOutput(j.Coalesce(p.Get("stderr"), j.Str("")))
	raw := stdout
	if stderr != "" {
		if stdout != "" {
			raw += "\n"
		}
		raw += stderr
	}
	return output{raw: raw, stdout: stdout, stderr: stderr,
		exit:    exitCode(j.Coalesce(p.Get("exitCode"), p.Get("exit_code"), p.Get("status"))),
		command: j.First(p.Get("command"), j.Str("")).JSString(), tool: j.First(p.Get("toolName"), j.Str("")).JSString()}, nil
}
func stringifyOutput(v j.Value) string {
	if v.Nullish() {
		return ""
	}
	if v.Kind == j.String {
		return v.Text
	}
	b, e := j.Stringify(v, 2)
	if e != nil {
		return v.JSString()
	}
	return string(b)
}
func exitCode(v j.Value) float64 {
	if v.Nullish() || v.Kind == j.String && v.Text == "" {
		return 0
	}
	if v.Kind == j.Number && !math.IsInf(v.Num, 0) && !math.IsNaN(v.Num) {
		return v.Num
	}
	s := j.Trim(v.JSString())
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
func defaults() j.Value {
	return j.Obj(j.Field("minRawBytes", j.Num(2048)), j.Field("maxSummaryLines", j.Num(8)), j.Field("maxKeyLines", j.Num(12)), j.Field("maxErrorLines", j.Num(8)))
}
func thresholds(v j.Value) j.Value {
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
func stringsValue(values []string) j.Value {
	v := j.Arr()
	for _, s := range values {
		v.Items = append(v.Items, j.Str(s))
	}
	return v
}
