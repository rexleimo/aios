package inward

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

// NormalizeRuntimeIdentity is audit formatting only. Authority still comes from
// the canonical write path; a normalized human/broker claim grants nothing.
func (o *Owner) NormalizeRuntimeIdentity(value any) (map[string]any, error) {
	identity := store.NormalizeRuntimeIdentity(value)
	if identity == nil {
		return nil, nil
	}
	out := make(map[string]any, 11)
	for _, key := range []string{"producerType", "principalId", "agentId", "role", "sessionId", "runId", "activationId", "policyRevision", "sourceRef", "sourceHash", "capabilities"} {
		out[key] = identity[key]
	}
	return out, nil
}
