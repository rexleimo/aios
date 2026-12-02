package inward

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/protocol/values"
)

// canonical passes typed DTOs through the shared wire projection into plain Go values.
func canonical(value any) (any, error) {
	encoded, err := values.Encode(value)
	if err != nil {
		return nil, err
	}
	return values.Decode(encoded)
}
