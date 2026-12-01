package maintenance_test

import (
	"context"
	"testing"

	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
)

func TestStorageUseMigration(t *testing.T) {
	cases := []struct {
		kind         string
		target       string
		wantPrevious string
		wantEvents   int
		wantSource   string
		wantManifest int
	}{
		{"file-split", "split", "file", 1, "file", 1},
		{"split-file", "file", "split", 1, "split", 1},
		{"populated", "split", "file", 0, "none", 1},
		{"legacy", "split", "file", 1, "legacy", 1},
		{"same-empty", "file", "file", 0, "legacy", 0},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			p := serviceFixture(t)
			switch tc.kind {
			case "file-split":
				p.seed("file")
			case "split-file":
				p.seed("split")
			case "populated":
				p.seed("file")
				p.put(".aios/memo/split/events/default/1.json", `{"eventId":"target","text":"existing","ts":"2026-01-01T00:00:00Z"}`)
			case "legacy":
				p.put("memory/context-db/sessions/workspace-memory--default/l2-events.jsonl", `{"kind":"memo","eventId":"legacy-fixed","text":"legacy","ts":"2026-01-01T00:00:00Z","seq":2}`+"\n")
			}
			actual, err := m.Use(context.Background(), p.s, tc.target)
			if err != nil {
				t.Fatal(err)
			}
			validBuiltAt(t, actual.Manifest.BuiltAt)
			if actual.Active != tc.target || actual.Previous != tc.wantPrevious {
				t.Fatalf("%s: active/previous = (%q, %q); want (%q, %q)", tc.kind, actual.Active, actual.Previous, tc.target, tc.wantPrevious)
			}
			if actual.Migrated.Events != tc.wantEvents || actual.Migrated.Source != tc.wantSource {
				t.Fatalf("%s: migrated = %+v; want events=%d source=%q", tc.kind, actual.Migrated, tc.wantEvents, tc.wantSource)
			}
			if actual.Manifest.Storage != tc.target || actual.Manifest.Records != tc.wantManifest {
				t.Fatalf("%s: manifest = %+v; want storage=%q records=%d", tc.kind, actual.Manifest, tc.target, tc.wantManifest)
			}
		})
	}
}
