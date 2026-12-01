package compatibility

import (
	"errors"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"strings"
)

// JSONClone is the source normalize.clone operation: scalars keep their exact
// value; objects/arrays pass through canonical JSON projection and ordered parse.
func JSONClone(value Value) (Value, error) {
	if value.Kind != j.Object && value.Kind != j.Array {
		return value, nil
	}
	bytes, e := j.Stringify(value, 0)
	if e != nil {
		var circular *j.CircularError
		if errors.As(e, &circular) {
			return Value{}, &Error{Name: "TypeError", Message: circularMessage(value)}
		}
		return Value{}, e
	}
	clone, error := j.Parse(bytes)
	return j.References(clone), error
}

type circularStep struct {
	value Value
	key   string
}

func circularConstructor(value Value) string {
	if value.Kind == j.Array {
		return "Array"
	}
	return "Object"
}
func circularEdge(parent Value, key string) string {
	if parent.Kind == j.Array {
		return "index " + key
	}
	return "property '" + key + "'"
}

// V8 shows two leading edges and one trailing edge for long circular paths.
// Traversal uses canonical ordered keys and identity; serialization stays in j.
func circularMessage(root Value) string {
	var stack []circularStep
	active := map[j.ReferenceKey]int{}
	var visit func(Value, string) string
	visit = func(value Value, key string) string {
		if value.Kind != j.Object && value.Kind != j.Array {
			return ""
		}
		identity, hasIdentity := j.Identity(value)
		if start, found := active[identity]; hasIdentity && found {
			var out strings.Builder
			out.WriteString("Converting circular structure to JSON\n    --> starting at object with constructor '" + circularConstructor(value) + "'")
			steps := stack[start:]
			for i := 1; i < len(steps); i++ {
				if len(steps) > 4 && i == 3 {
					out.WriteString("\n    |     ...")
					i = len(steps) - 1
				}
				out.WriteString("\n    |     " + circularEdge(steps[i-1].value, steps[i].key) + " -> object with constructor '" + circularConstructor(steps[i].value) + "'")
			}
			out.WriteString("\n    --- " + circularEdge(stack[len(stack)-1].value, key) + " closes the circle")
			return out.String()
		}
		if hasIdentity {
			active[identity] = len(stack)
			defer delete(active, identity)
		}
		stack = append(stack, circularStep{value, key})
		defer func() { stack = stack[:len(stack)-1] }()
		for _, property := range value.Keys() {
			if message := visit(value.Get(property), property); message != "" {
				return message
			}
		}
		return ""
	}
	return visit(root, "")
}
