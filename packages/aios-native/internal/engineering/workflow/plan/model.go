// Package plan owns the source-compatible canonical planning data model.
package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Value = j.Value

func Object(pairs ...any) Value {
	v := j.Obj()
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Set(pairs[i].(string), Of(pairs[i+1]))
	}
	return v
}
func Of(v any) Value {
	switch x := v.(type) {
	case Value:
		return x
	case string:
		return j.Str(x)
	case bool:
		return j.Bool(x)
	case int:
		return j.Num(float64(x))
	case float64:
		return j.Num(x)
	case nil:
		return Value{Kind: j.Null}
	case []string:
		a := j.Arr()
		for _, s := range x {
			a.Items = append(a.Items, j.Str(s))
		}
		return a
	default:
		panic(fmt.Sprintf("unsupported owned JSON value %T", v))
	}
}
func S(v Value) string               { return j.First(v, j.Str("")).JSString() }
func Trim(v Value) string            { return text16.TrimSpace(S(v)) }
func Or(v Value, fallback any) Value { return j.First(v, Of(fallback)) }
func Default(v Value, fallback any) Value {
	if v.Kind == j.Undefined {
		return Of(fallback)
	}
	return v
}
func Now() string            { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
func Hash(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
func Bytes(v Value, indent int) []byte {
	raw, err := j.Stringify(v, indent)
	if err != nil {
		panic(err)
	}
	return raw
}
func Parse(raw []byte) (Value, error) { return j.Parse(raw) }
func Equal(a, b Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	if a.Kind == j.Undefined {
		return true
	}
	if a.Kind == j.Object {
		ak, bk := a.Keys(), b.Keys()
		if len(ak) != len(bk) {
			return false
		}
		for _, k := range ak {
			if !Equal(a.Get(k), b.Get(k)) {
				return false
			}
		}
		return true
	}
	if a.Kind == j.Array {
		if len(a.Items) != len(b.Items) {
			return false
		}
		for i := range a.Items {
			if !Equal(a.Items[i], b.Items[i]) {
				return false
			}
		}
		return true
	}
	return string(Bytes(a, 0)) == string(Bytes(b, 0))
}
func Has(v Value, key string) bool { return v.Get(key).Kind != j.Undefined }
func List(v Value) []Value {
	if v.Kind == j.Array {
		return v.Items
	}
	return []Value{}
}
func Includes(values string, value string) bool {
	for _, s := range strings.Split(values, "|") {
		if s == value {
			return true
		}
	}
	return false
}
func StringList(v Value) Value {
	out := j.Arr()
	seen := map[string]bool{}
	for _, x := range List(v) {
		s := Trim(x)
		if s != "" && !seen[s] {
			seen[s] = true
			out.Items = append(out.Items, j.Str(s))
		}
	}
	return out
}
func ContextRequirement(raw Value, index int) Value {
	if raw.Kind == j.String {
		ref := Trim(raw)
		if ref == "" {
			return Of(nil)
		}
		return Object("ref", ref, "reason", "Declared required context", "required", true, "verification", j.Arr())
	}
	if raw.Kind != j.Object {
		return Of(nil)
	}
	ref := Trim(j.First(raw.Get("ref"), raw.Get("path")))
	if ref == "" {
		return Of(nil)
	}
	value := Object("ref", ref, "reason", Trim(Or(raw.Get("reason"), fmt.Sprintf("Declared context requirement %d", index+1))), "required", !(raw.Get("required").Kind == j.Boolean && !raw.Get("required").Bool), "verification", StringList(raw.Get("verification")))
	if raw.Get("expectedHash").Truthy() {
		value.Set("expectedHash", j.Str(Trim(raw.Get("expectedHash"))))
	}
	return value
}
func NormalizeTask(raw Value, index int) Value {
	id := Trim(Or(raw.Get("id"), fmt.Sprintf("t%d", index+1)))
	status := S(raw.Get("status"))
	if !Includes("pending|in_progress|done|blocked|skipped", status) {
		status = "pending"
	}
	deps := j.Arr()
	for _, item := range List(raw.Get("dependsOn")) {
		deps.Items = append(deps.Items, j.Str(item.JSString()))
	}
	requirements := j.Arr()
	for i, x := range List(raw.Get("contextRequirements")) {
		item := ContextRequirement(x, i)
		if item.Kind != j.Null {
			requirements.Items = append(requirements.Items, item)
		}
	}
	return Object("id", id, "title", Trim(Or(raw.Get("title"), id)), "status", status, "acceptance", Trim(raw.Get("acceptance")), "dependsOn", deps, "targets", StringList(raw.Get("targets")), "allowedWrites", StringList(raw.Get("allowedWrites")), "contextRequirements", requirements, "interfaces", StringList(raw.Get("interfaces")), "verification", StringList(raw.Get("verification")), "contextRevision", Trim(raw.Get("contextRevision")), "contextCandidateConfirmationId", Trim(raw.Get("contextCandidateConfirmationId")), "updatedAt", Or(raw.Get("updatedAt"), nil))
}
func NormalizeEvidence(raw Value) Value {
	kind := S(raw.Get("kind"))
	if !Includes("command|path|note|test", kind) {
		kind = "note"
	}
	return Object("kind", kind, "value", Trim(raw.Get("value")), "at", Or(raw.Get("at"), Now()))
}
func Build(raw Value) Value {
	title := Trim(Or(raw.Get("title"), "Untitled plan"))
	objective := Trim(j.First(raw.Get("objective"), raw.Get("title"), j.Str("")))
	route := S(raw.Get("route"))
	if !Includes("design|implement|debug|verify|ops|team|harness|unknown", route) {
		route = "unknown"
	}
	status := S(raw.Get("status"))
	if !Includes("active|approved|executing|done|blocked", status) {
		status = "active"
	}
	tasks := j.Arr()
	input := List(raw.Get("tasks"))
	if len(input) == 0 {
		input = Seed(objective, route)
	}
	for i, x := range input {
		tasks.Items = append(tasks.Items, NormalizeTask(x, i))
	}
	evidence := j.Arr()
	for _, x := range List(raw.Get("evidence")) {
		item := NormalizeEvidence(x)
		if item.Get("value").Truthy() {
			evidence.Items = append(evidence.Items, item)
		}
	}
	created := Default(raw.Get("createdAt"), Now())
	skills := StringList(raw.Get("skills"))
	return Object("schemaVersion", 3, "title", title, "objective", objective, "workItemId", Trim(raw.Get("workItemId")), "status", status, "relativePath", Default(raw.Get("relativePath"), ""), "absolutePath", Default(raw.Get("absolutePath"), ""), "client", Default(raw.Get("client"), "unknown"), "sessionId", Trim(raw.Get("sessionId")), "source", Default(raw.Get("source"), "aios-plan"), "createdAt", created, "updatedAt", created, "route", route, "contextRevision", Trim(raw.Get("contextRevision")), "skills", skills, "tasks", tasks, "evidence", evidence)
}
func NormalizeWrite(v Value) Value {
	version := v.Get("schemaVersion").JSNumber()
	if version < 3 || version != version {
		version = 3
	}
	v.Set("schemaVersion", j.Num(version))
	v.Set("contextRevision", j.Str(Trim(v.Get("contextRevision"))))
	tasks := j.Arr()
	for i, x := range List(v.Get("tasks")) {
		tasks.Items = append(tasks.Items, NormalizeTask(x, i))
	}
	v.Set("tasks", tasks)
	return v
}
func Gate(v Value) Value {
	reasons := j.Arr()
	if v.Kind != j.Object && v.Kind != j.Array {
		return Object("ok", false, "reasons", j.Arr(j.Str("no plan state")))
	}
	open := []string{}
	for _, t := range List(v.Get("tasks")) {
		if !Includes("done|skipped", S(t.Get("status"))) {
			open = append(open, S(t.Get("id")))
		}
	}
	if len(open) > 0 {
		reasons.Items = append(reasons.Items, j.Str(fmt.Sprintf("%d task(s) not done: %s", len(open), strings.Join(open, ", "))))
	}
	if len(List(v.Get("evidence"))) == 0 {
		reasons.Items = append(reasons.Items, j.Str("no verification evidence attached (use plan add-evidence)"))
	}
	return Object("ok", len(reasons.Items) == 0, "reasons", reasons)
}
func Progress(v Value) Value {
	if v.Nullish() {
		return Of(nil)
	}
	done := 0
	next := Of(nil)
	tasks := List(v.Get("tasks"))
	for _, t := range tasks {
		if Includes("done|skipped", S(t.Get("status"))) {
			done++
		}
		if next.Kind == j.Null && Includes("pending|in_progress", S(t.Get("status"))) {
			next = t
		}
	}
	return Object("route", Or(v.Get("route"), "unknown"), "status", v.Get("status"), "tasksDone", done, "tasksTotal", len(tasks), "evidenceCount", len(List(v.Get("evidence"))), "nextTask", next)
}
