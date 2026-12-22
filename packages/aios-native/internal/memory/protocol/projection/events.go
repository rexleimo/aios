// Package projection projects canonical store events into plain Go maps.
package projection

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

var eventKeys = []string{
	"schemaVersion", "eventId", "storage", "space", "spaceKey", "seq", "ts",
	"role", "kind", "text", "refs", "scope", "agent", "claimStatus",
	"trustClass", "redactions", "provenance", "entities", "confidence", "evidenceRef", "promotionOf",
	"patchOf", "validAt", "supersedes", "supersedeDenied", "turn", "legacy", "invalidAt",
	"supersededBy", "matchScore",
}

func Event(e store.Event, _ bool) map[string]any {
	if e == nil {
		return nil
	}
	out := make(map[string]any, len(e))
	for _, key := range eventKeys {
		v, present := e[key]
		if !present {
			continue
		}
		switch key {
		case "provenance":
			v = store.ProvenanceDocument(v)
		case "supersedeDenied":
			denials := []map[string]any{}
			switch rows := v.(type) {
			case []store.Event:
				for _, row := range rows {
					denials = append(denials, map[string]any{
						"eventId": row["eventId"],
						"reason":  row["reason"],
					})
				}
			case []any:
				for _, raw := range rows {
					row := store.Fields(raw)
					denials = append(denials, map[string]any{
						"eventId": row["eventId"],
						"reason":  row["reason"],
					})
				}
			}
			v = denials
		}
		out[key] = v
	}
	return out
}

func Events(events []store.Event, normalized bool) []any {
	out := make([]any, len(events))
	for i, event := range events {
		out[i] = Event(event, normalized)
	}
	return out
}

func Fixed(fields map[string]any, keys ...string) map[string]any {
	out := make(map[string]any, len(keys))
	for _, key := range keys {
		if value, exists := fields[key]; exists {
			out[key] = value
		}
	}
	return out
}
