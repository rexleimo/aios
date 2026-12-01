package maintenance_test

import (
	"context"
	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
	"testing"
)

func TestStorageUseDTO(t *testing.T) {
	for _, kind := range []string{"file-split", "split-file", "populated", "legacy", "all-space", "same-empty"} {
		t.Run(kind, func(t *testing.T) {
			p := serviceFixture(t)
			target := "split"
			switch kind {
			case "file-split", "all-space":
				p.seed("file")
			case "split-file":
				p.seed("split")
				target = "file"
			case "populated":
				p.seed("file")
				p.put(".aios/memo/split/events/default/1.json", `{"eventId":"target","text":"existing","ts":"2026-01-01Z"}`)
			case "legacy":
				p.put("memory/context-db/sessions/workspace-memory--default/l2-events.jsonl", `{"kind":"memo","eventId":"legacy-fixed","text":"legacy","ts":"2026-01-01Z","seq":2}`+"\n")
			case "same-empty":
				target = "file"
			}
			expected := p.oracle("use", map[string]any{"target": target})
			actual, e := m.Use(context.Background(), p.s, target)
			if expected["failure"] == nil {
				validBuiltAt(t, expected["value"].(map[string]any)["manifest"].(map[string]any)["builtAt"], actual.Manifest.BuiltAt)
				delete(expected["value"].(map[string]any)["manifest"].(map[string]any), "builtAt")
				actual.Manifest.BuiltAt = ""
				deleteExpected := expected["value"].(map[string]any)["manifest"].(map[string]any)
				deleteExpected["builtAt"] = ""
			}
			p.equal(expected, actual, e)
		})
	}
}
