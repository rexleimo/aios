// Package projection retains declared DTO property order without inventing
// insertion history for arbitrary Go maps.
package projection

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var eventKeys = []string{"schemaVersion", "eventId", "storage", "space", "spaceKey", "seq", "ts", "role", "kind", "text", "refs", "scope", "agent", "claimStatus", "provenance", "entities", "confidence", "evidenceRef", "promotionOf", "validAt", "supersedes", "supersedeDenied", "turn", "legacy", "invalidAt", "supersededBy", "matchScore"}

func Event(e store.Event, normalized bool) *text16.Object {
	if e == nil {
		return nil
	}
	out := text16.Ordered()
	for _, key := range eventKeys {
		v, present := e[key]
		if !present {
			if normalized && (key == "seq" || key == "turn" || key == "legacy") {
				out.Set(key, text16.Undefined{})
			}
			continue
		}
		switch key {
		case "provenance":
			v = store.ProvenanceDocument(v)
		case "supersedeDenied":
			denials := []any{}
			switch rows := v.(type) {
			case []store.Event:
				for _, row := range rows {
					denials = append(denials, text16.Ordered(text16.Field{Key: "eventId", Value: row["eventId"]}, text16.Field{Key: "reason", Value: row["reason"]}))
				}
			case []any:
				for _, raw := range rows {
					row := store.Fields(raw)
					denials = append(denials, text16.Ordered(text16.Field{Key: "eventId", Value: row["eventId"]}, text16.Field{Key: "reason", Value: row["reason"]}))
				}
			}
			v = denials
		}
		out.Set(key, v)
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
func Fixed(fields map[string]any, keys ...string) *text16.Object {
	o := text16.Ordered()
	for _, key := range keys {
		if value, exists := fields[key]; exists {
			o.Set(key, value)
		}
	}
	return o
}
