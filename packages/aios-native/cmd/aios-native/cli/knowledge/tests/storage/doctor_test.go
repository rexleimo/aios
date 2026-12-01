package storage_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestStorageDoctor(t *testing.T) {
	for _, kind := range []string{"missing-manifest", "bad-config", "bad-jsonl", "bad-split-json", "stale", "wrong-count", "missing-docs", "bad-manifest", "false-manifest", "truthy-manifest", "ignored-rest"} {
		t.Run(kind, func(t *testing.T) {
			p := newPair(t)
			storage := "file"
			if kind == "bad-split-json" {
				storage = "split"
			}
			p.seed(storage)
			switch kind {
			case "bad-config":
				p.put(configPath, "{bad")
			case "bad-jsonl":
				p.put(".aios/memo/file/events.jsonl", first+"\n{bad\n")
			case "bad-split-json":
				p.put(".aios/memo/split/events/default/bad.json", "{bad")
			case "stale", "wrong-count", "missing-docs":
				p.compare("storage", "rebuild")
				if kind == "stale" {
					p.put(".aios/memo/file/pinned/new.md", "changed")
				}
				if kind == "wrong-count" {
					for _, w := range []string{p.node, p.native} {
						file := filepath.Join(w, ".aios/memo/derived/file/manifest.json")
						value := normalized(t, read(t, file)).(map[string]any)
						value["records"] = float64(99)
						write(t, file, jsonText(t, value))
					}
				}
				if kind == "missing-docs" {
					p.rm(".aios/memo/derived/file/docs.jsonl")
				}
			case "bad-manifest":
				p.put(".aios/memo/derived/file/manifest.json", "{bad")
			case "false-manifest":
				p.put(".aios/memo/derived/file/manifest.json", "false")
			case "truthy-manifest":
				p.put(".aios/memo/derived/file/manifest.json", "{}")
				p.put(".aios/memo/derived/file/docs.jsonl", "")
			}
			before := canonical(t, p.native, storage)
			want, got := p.compare("storage", "doctor", "ignored")
			unchanged(t, before, p.native, storage)
			if want.Exit == 1 {
				if got.Exit != 1 || got.Err != "" || !strings.HasPrefix(got.Out, "Memo storage doctor: error\n") {
					t.Fatal("false report must print then silently exit1")
				}
			}
			if kind == "bad-config" && read(t, filepath.Join(p.native, configPath)) != "{bad" {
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
