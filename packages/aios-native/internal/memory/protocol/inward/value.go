package inward

import (
	"fmt"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/protocol/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Typed DTOs pass through the shared wire projection, then into the established
// canonical JSON value. This retains undefined own fields and ordered objects;
// ordinary maps cannot silently invent an insertion history.
func canonical(value any) (j.Value, error) {
	encoded, err := values.Encode(value)
	if err != nil {
		return j.Value{}, err
	}
	decoded, err := values.Decode(encoded)
	if err != nil {
		return j.Value{}, err
	}
	return ordered(decoded)
}
func ordered(value any) (j.Value, error) {
	switch v := value.(type) {
	case nil:
		return j.Value{Kind: j.Null}, nil
	case text16.Undefined:
		return j.Value{}, nil
	case bool:
		return j.Bool(v), nil
	case string:
		return j.Str(v), nil
	case float64:
		return j.Num(v), nil
	case []any:
		items := make([]j.Value, len(v))
		for index, item := range v {
			result, err := ordered(item)
			if err != nil {
				return j.Value{}, err
			}
			items[index] = result
		}
		return j.Arr(items...), nil
	case *text16.Object:
		out := j.Obj()
		for _, member := range v.Entries() {
			result, err := ordered(member.Value)
			if err != nil {
				return j.Value{}, err
			}
			out.Set(member.Key, result)
		}
		return out, nil
	default:
		return j.Value{}, fmt.Errorf("Memo value %T is outside the canonical JSON port", value)
	}
}
