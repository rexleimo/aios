package maintenance_test

import (
	"context"
	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
	"testing"
)

func TestStorageStatusDTO(t *testing.T) {
	for _, kind := range []string{"empty", "blank-config", "bad-config", "malformed-both", "inactive-normalization", "manifest-existence"} {
		t.Run(kind, func(t *testing.T) {
			p := serviceFixture(t)
			switch kind {
			case "blank-config":
				p.put(".aios/memo/config.json", " \t\n")
			case "bad-config":
				p.put(".aios/memo/config.json", "{bad")
			case "malformed-both":
				p.seed("file")
				p.put(".aios/memo/file/events.jsonl", "{bad\n")
				p.put(".aios/memo/split/events/default/bad.json", "{bad")
			case "inactive-normalization":
				p.seed("file")
				p.put(".aios/memo/split/events/default/bad.json", `{"text":"x","scope":"invalid"}`)
			case "manifest-existence":
				p.put(".aios/memo/derived/file/manifest.json", "{bad")
			}
			expected := p.oracle("status", nil)
			actual, e := m.Status(context.Background(), p.s)
			p.equal(expected, actual, e)
		})
	}
}
