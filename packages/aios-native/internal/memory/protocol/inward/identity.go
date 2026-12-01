package inward

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// NormalizeRuntimeIdentity is audit formatting only. Authority still comes from
// the canonical write path; a normalized human/broker claim grants nothing.
func (o *Owner) NormalizeRuntimeIdentity(value j.Value) (j.Value, error) {
	raw, err := memo(value)
	if err != nil {
		return j.Value{}, err
	}
	identity := store.NormalizeRuntimeIdentity(raw)
	if identity == nil {
		return j.Value{Kind: j.Null}, nil
	}
	out := text16.Ordered()
	for _, key := range []string{"producerType", "principalId", "agentId", "role", "sessionId", "runId", "activationId", "policyRevision", "sourceRef", "sourceHash", "capabilities"} {
		out.Set(key, identity[key])
	}
	return canonical(out)
}
