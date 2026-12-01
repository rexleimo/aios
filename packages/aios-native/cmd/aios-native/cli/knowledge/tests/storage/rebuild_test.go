package storage_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func checkDigest(t *testing.T, workspace, storage string) {
	t.Helper()
	base := filepath.Join(workspace, ".aios/memo")
	raw := read(t, filepath.Join(base, "derived", storage, "manifest.json"))
	var manifest struct {
		Source struct {
			Digest string
			Files  []string
			Bytes  int
		}
		Records int
		Docs    string
		BuiltAt string
	}
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	bytes := 0
	for _, name := range manifest.Source.Files {
		b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
		bytes += len(b)
	}
	if hex.EncodeToString(h.Sum(nil)) != manifest.Source.Digest || bytes != manifest.Source.Bytes || manifest.Docs != "docs.jsonl" {
		t.Fatal("not exact path/NUL/bytes/NUL digest")
	}
}
func TestStorageRebuild(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			p := newPair(t)
			p.seed(storage)
			for _, name := range []string{"z", "ä", "é", "nested/1"} {
				p.put(".aios/memo/"+storage+"/pinned/"+name+".md", "raw\x00\xff\r\n")
			}
			if storage == "split" {
				p.put(".aios/memo/split/events/orphan.json", "top-level digest only")
			}
			before := canonical(t, p.native, storage)
			p.compare("storage", "rebuild", "ignored")
			unchanged(t, before, p.native, storage)
			checkDigest(t, p.native, storage)
			node := normalized(t, read(t, filepath.Join(p.node, ".aios/memo/derived", storage, "manifest.json"))).(map[string]any)
			native := normalized(t, read(t, filepath.Join(p.native, ".aios/memo/derived", storage, "manifest.json"))).(map[string]any)
			delete(node, "builtAt")
			delete(native, "builtAt")
			if !reflect.DeepEqual(node, native) {
				t.Fatalf("manifest mismatch Node=%#v Go=%#v", node, native)
			}
			if read(t, filepath.Join(p.node, ".aios/memo/derived", storage, "docs.jsonl")) != read(t, filepath.Join(p.native, ".aios/memo/derived", storage, "docs.jsonl")) {
				t.Fatal("derived docs differ")
			}
		})
	}
}
func TestStorageRebuildConfig(t *testing.T) {
	for _, kind := range []string{"empty", "bad-config", "invalid-selected-json", "invalid-selected-normalization"} {
		t.Run(kind, func(t *testing.T) {
			p := newPair(t)
			switch kind {
			case "bad-config":
				p.put(configPath, "{bad")
			case "invalid-selected-json":
				p.put(".aios/memo/file/events.jsonl", "{bad\n")
			case "invalid-selected-normalization":
				p.put(".aios/memo/file/events.jsonl", `{"text":"x","scope":"invalid"}`+"\n")
			}
			p.compare("storage", "rebuild")
			if kind == "bad-config" && read(t, filepath.Join(p.native, configPath)) != "{bad" {
				t.Fatal("rebuild activated/repaired config")
			}
		})
	}
}
