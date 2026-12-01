package wire

import (
	_ "embed"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"math"
	"strconv"
	"strings"
)

//go:embed schemas.json
var schemaBytes []byte
var schemas = func() d.Value { v, e := j.Parse(schemaBytes); d.Must(e); return v.Get("definitions") }()

func validEnvelope(v d.Value) bool {
	return len(validate(schemas.Get("JSONRPCMessageSchema"), v, nil)) == 0 && v.Get("method").Kind == j.String
}
func validation(request d.Value) string {
	name := map[string]string{"initialize": "InitializeRequestSchema", "tools/call": "CallToolRequestSchema", "tools/list": "ListToolsRequestSchema", "ping": "PingRequestSchema"}[request.Get("method").Text]
	issues := validate(schemas.Get(name), request, nil)
	if len(issues) == 0 {
		return ""
	}
	b, e := j.Stringify(d.A(issues...), 2)
	d.Must(e)
	return string(b)
}
func typename(v d.Value) string {
	switch v.Kind {
	case j.Undefined:
		return "undefined"
	case j.Null:
		return "null"
	case j.Boolean:
		return "boolean"
	case j.Number:
		return "number"
	case j.String:
		return "string"
	case j.Array:
		return "array"
	default:
		return "object"
	}
}
func issue(expected string, v d.Value, path []d.Value) d.Value {
	return d.O(d.F("expected", d.S(expected)), d.F("code", d.S("invalid_type")), d.F("path", d.A(path...)), d.F("message", d.S("Invalid input: expected "+expected+", received "+typename(v))))
}
func child(path []d.Value, k d.Value) []d.Value { return append(append([]d.Value{}, path...), k) }

// Schema data is frozen from SDK 1.29, including strict envelopes and nested
// capability schemas. This interpreter operates on canonical JSON values;
// it does not execute JavaScript, generate handlers or enforce tool inputSchema.
func validate(schema, v d.Value, path []d.Value) []d.Value {
	kind := schema.Get("type").Text
	issues := []d.Value{}
	switch kind {
	case "unknown":
		return nil
	case "optional":
		if v.Kind == j.Undefined {
			return nil
		}
		return validate(schema.Get("inner"), v, path)
	case "pipe":
		if v.Kind == j.Object && len(v.Keys()) == 0 {
			v = d.O(d.F("form", d.O()))
		}
		return validate(schema.Get("out"), v, path)
	case "intersection":
		return append(validate(schema.Get("left"), v, path), validate(schema.Get("right"), v, path)...)
	case "custom":
		if v.Kind == j.Object || v.Kind == j.Array {
			return nil
		}
		return []d.Value{d.O(d.F("code", d.S("custom")), d.F("path", d.A(path...)), d.F("message", d.S("Invalid input")))}
	case "union":
		errors := []d.Value{}
		for _, option := range schema.Get("options").Items {
			failure := validate(option, v, path)
			if len(failure) == 0 {
				return nil
			}
			errors = append(errors, d.A(failure...))
		}
		return []d.Value{d.O(d.F("code", d.S("invalid_union")), d.F("errors", d.A(errors...)), d.F("path", d.A(path...)), d.F("message", d.S("Invalid input")))}
	case "literal", "enum":
		vals := schema.Get("values")
		for _, x := range vals.Items {
			if d.Equal(x, v) {
				return nil
			}
		}
		stringsList := []string{}
		for _, x := range vals.Items {
			b, _ := j.Stringify(x, 0)
			stringsList = append(stringsList, string(b))
		}
		message := "Invalid input: expected " + strings.Join(stringsList, "|")
		if kind == "enum" && len(vals.Items) > 1 {
			message = "Invalid option: expected one of " + strings.Join(stringsList, "|")
		}
		return []d.Value{d.O(d.F("code", d.S("invalid_value")), d.F("values", vals), d.F("path", d.A(path...)), d.F("message", d.S(message)))}
	case "object", "record":
		if v.Kind != j.Object {
			return []d.Value{issue(kind, v, path)}
		}
		shape := schema.Get("shape")
		if kind == "record" {
			for _, k := range v.Keys() {
				issues = append(issues, validate(schema.Get("value"), v.Get(k), child(path, d.S(k)))...)
			}
			return issues
		}
		for _, k := range shape.Keys() {
			issues = append(issues, validate(shape.Get(k), v.Get(k), child(path, d.S(k)))...)
		}
		extra := []d.Value{}
		for _, k := range v.Keys() {
			if shape.Get(k).Kind == j.Undefined {
				if schema.Get("catchall").Get("type").Text == "never" {
					extra = append(extra, d.S(k))
				} else if schema.Get("catchall").Kind != j.Undefined {
					issues = append(issues, validate(schema.Get("catchall"), v.Get(k), child(path, d.S(k)))...)
				}
			}
		}
		if len(extra) > 0 {
			names := []string{}
			for _, x := range extra {
				names = append(names, strconv.Quote(x.Text))
			}
			noun := "key"
			if len(extra) > 1 {
				noun = "keys"
			}
			issues = append(issues, d.O(d.F("code", d.S("unrecognized_keys")), d.F("keys", d.A(extra...)), d.F("path", d.A(path...)), d.F("message", d.S("Unrecognized "+noun+": "+strings.Join(names, ", ")))))
		}
		return issues
	case "array":
		if v.Kind != j.Array {
			return []d.Value{issue("array", v, path)}
		}
		for i, x := range v.Items {
			issues = append(issues, validate(schema.Get("element"), x, child(path, d.N(float64(i))))...)
		}
		return issues
	case "number":
		if v.Kind != j.Number || math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			return []d.Value{issue("number", v, path)}
		}
		if schema.Get("safeint").Bool {
			if math.Trunc(v.Num) != v.Num {
				return []d.Value{d.O(d.F("expected", d.S("int")), d.F("format", d.S("safeint")), d.F("code", d.S("invalid_type")), d.F("path", d.A(path...)), d.F("message", d.S("Invalid input: expected int, received number")))}
			}
			if math.Abs(v.Num) > 9007199254740991 {
				high := v.Num > 0
				code, bound, sign := "too_small", "minimum", ">="
				n := -9007199254740991.0
				if high {
					code, bound, sign = "too_big", "maximum", "<="
					n = -n
				}
				return []d.Value{d.O(d.F("origin", d.S("int")), d.F("code", d.S(code)), d.F(bound, d.N(n)), d.F("inclusive", d.B(true)), d.F("path", d.A(path...)), d.F("message", d.S("Too "+map[bool]string{true: "big", false: "small"}[high]+": expected int to be "+sign+j.NumberString(n))))}
			}
		}
		return nil
	case "string", "boolean":
		if typename(v) != kind {
			return []d.Value{issue(kind, v, path)}
		}
		return nil
	default:
		return []d.Value{issue("never", v, path)}
	}
}
