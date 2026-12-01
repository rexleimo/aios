package maintenance_test

import (
	"context"
	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStorageDerivedDTO(t *testing.T) {
	for _, kind := range []string{"file", "split", "empty", "orphan", "raw-bytes", "ordering", "strict-bad-config"} {
		t.Run(kind, func(t *testing.T) {
			p := serviceFixture(t)
			storage := "file"
			if kind == "split" || kind == "orphan" {
				storage = "split"
			}
			if kind != "empty" && kind != "strict-bad-config" {
				p.seed(storage)
			}
			if kind == "orphan" {
				p.put(".aios/memo/split/events/orphan.json", "digest only")
			}
			if kind == "raw-bytes" {
				p.put(".aios/memo/file/pinned/raw.md", "\x00\xff\r\n")
			}
			if kind == "ordering" {
				for _, n := range []string{"z", "ä", "é", "nested/1"} {
					p.put(".aios/memo/file/pinned/"+n+".md", n)
				}
			}
			if kind == "strict-bad-config" {
				p.put(".aios/memo/config.json", "{bad")
				storage = ""
			}
			before := snapshot(t, filepath.Join(p.native, ".aios/memo", storage))
			expected := p.oracle("rebuild", map[string]any{"storage": storage})
			actual, e := m.Rebuild(context.Background(), p.s, storage)
			if expected["failure"] == nil {
				validBuiltAt(t, expected["value"].(map[string]any)["builtAt"], actual.BuiltAt)
				expected["value"].(map[string]any)["builtAt"] = ""
				actual.BuiltAt = ""
			}
			p.equal(expected, actual, e)
			after := snapshot(t, filepath.Join(p.native, ".aios/memo", storage))
			if storage != "" && !reflect.DeepEqual(before, after) {
				t.Fatal("rebuild changed canonical bytes")
			}
		})
	}
}
