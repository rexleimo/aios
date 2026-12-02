package storage_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestStorageDoctor(t *testing.T) {
	cases := []struct {
		kind     string
		wantExit int
		wantSub  string
	}{
		{"missing-manifest", 0, "Memo storage doctor: ok\n"},
		{"bad-config", 1, "Memo storage doctor: error\n"},
		{"bad-jsonl", 1, "Memo storage doctor: error\n"},
		{"bad-split-json", 1, "Memo storage doctor: error\n"},
		{"stale", 1, "Memo storage doctor: error\n"},
		{"wrong-count", 1, "Memo storage doctor: error\n"},
		{"missing-docs", 1, "Memo storage doctor: error\n"},
		{"bad-manifest", 1, "Memo storage doctor: error\n"},
		{"false-manifest", 0, "Memo storage doctor: ok\n"},
		{"truthy-manifest", 1, "Memo storage doctor: error\n"},
		{"ignored-rest", 0, "Memo storage doctor: ok\n"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			h := newHarness(t)
			storage := "file"
			if tc.kind == "bad-split-json" {
				storage = "split"
			}
			h.seed(storage)
			switch tc.kind {
			case "bad-config":
				h.put(configPath, "{bad")
			case "bad-jsonl":
				h.put(".aios/memo/file/events.jsonl", first+"\n{bad\n")
			case "bad-split-json":
				h.put(".aios/memo/split/events/default/bad.json", "{bad")
			case "stale", "wrong-count", "missing-docs":
				h.mustCall("storage", "rebuild")
				if tc.kind == "stale" {
					h.put(".aios/memo/file/pinned/new.md", "changed")
				}
				if tc.kind == "wrong-count" {
					file := filepath.Join(h.root, ".aios/memo/derived/file/manifest.json")
					value := normalized(t, read(t, file)).(map[string]any)
					value["records"] = float64(99)
					write(t, file, jsonText(t, value))
				}
				if tc.kind == "missing-docs" {
					h.rm(".aios/memo/derived/file/docs.jsonl")
				}
			case "bad-manifest":
				h.put(".aios/memo/derived/file/manifest.json", "{bad")
			case "false-manifest":
				h.put(".aios/memo/derived/file/manifest.json", "false")
			case "truthy-manifest":
				h.put(".aios/memo/derived/file/manifest.json", "{}")
				h.put(".aios/memo/derived/file/docs.jsonl", "")
			}
			before := canonical(t, h.root, storage)
			got := h.call("storage", "doctor", "ignored")
			unchanged(t, before, h.root, storage)
			if got.Exit != tc.wantExit || got.Err != "" || !strings.HasPrefix(got.Out, tc.wantSub) {
				t.Fatalf("kind=%s got=%+v wantExit=%d wantPrefix=%q", tc.kind, got, tc.wantExit, tc.wantSub)
			}
			if tc.kind == "bad-config" && read(t, filepath.Join(h.root, configPath)) != "{bad" {
				t.Fatal("doctor repaired config")
			}
		})
	}
}

func jsonText(t *testing.T, v any) string {
	t.Helper()
	b, err := text16.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
