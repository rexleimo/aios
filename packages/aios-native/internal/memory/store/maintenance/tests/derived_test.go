package maintenance_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
)

func TestStorageDerivedRebuild(t *testing.T) {
	cases := []struct {
		kind        string
		storage     string
		wantRecords int
		wantErr     bool
	}{
		{"file", "file", 1, false},
		{"split", "split", 1, false},
		{"empty", "file", 0, false},
		{"orphan", "split", 1, false},
		{"raw-bytes", "file", 1, false},
		{"ordering", "file", 1, false},
		{"strict-bad-config", "", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			p := serviceFixture(t)
			storage := tc.storage
			if tc.kind != "empty" && tc.kind != "strict-bad-config" {
				p.seed(storage)
			}
			if tc.kind == "orphan" {
				p.put(".aios/memo/split/events/orphan.json", "digest only")
			}
			if tc.kind == "raw-bytes" {
				p.put(".aios/memo/file/pinned/raw.md", "\x00\xff\r\n")
			}
			if tc.kind == "ordering" {
				for _, n := range []string{"z", "ä", "é", "nested/1"} {
					p.put(".aios/memo/file/pinned/"+n+".md", n)
				}
			}
			if tc.kind == "strict-bad-config" {
				p.put(".aios/memo/config.json", "{bad")
			}
			before := snapshot(t, filepath.Join(p.workspace, ".aios/memo", storage))
			actual, err := m.Rebuild(context.Background(), p.s, storage)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s, got %+v", tc.kind, actual)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			validBuiltAt(t, actual.BuiltAt)
			if actual.SchemaVersion != 1 || actual.Storage != storage || actual.Records != tc.wantRecords || actual.Source.Digest == "" {
				t.Fatalf("unexpected manifest: %+v", actual)
			}
			after := snapshot(t, filepath.Join(p.workspace, ".aios/memo", storage))
			if storage != "" && !reflect.DeepEqual(before, after) {
				t.Fatal("rebuild changed canonical bytes")
			}
		})
	}
}
