package storage_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
	totalBytes := 0
	for _, name := range manifest.Source.Files {
		b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
		totalBytes += len(b)
	}
	if hex.EncodeToString(h.Sum(nil)) != manifest.Source.Digest || totalBytes != manifest.Source.Bytes || manifest.Docs != "docs.jsonl" {
		t.Fatal("not exact path/NUL/bytes/NUL digest")
	}
}

func TestStorageRebuild(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			h := newHarness(t)
			h.seed(storage)
			for _, name := range []string{"z", "ä", "é", "nested/1"} {
				h.put(".aios/memo/"+storage+"/pinned/"+name+".md", "raw\x00\xff\r\n")
			}
			if storage == "split" {
				h.put(".aios/memo/split/events/orphan.json", "top-level digest only")
			}
			before := canonical(t, h.root, storage)
			got := h.mustCall("storage", "rebuild", "ignored")
			if !strings.Contains(got.Out, "Records: 2\n") {
				t.Fatalf("unexpected rebuild output: %+v", got)
			}
			unchanged(t, before, h.root, storage)
			checkDigest(t, h.root, storage)
			manifest := normalized(t, read(t, filepath.Join(h.root, ".aios/memo/derived", storage, "manifest.json"))).(map[string]any)
			if manifest["records"] != float64(2) || manifest["docs"] != "docs.jsonl" {
				t.Fatalf("unexpected manifest: %#v", manifest)
			}
			docs := strings.Split(strings.TrimSpace(read(t, filepath.Join(h.root, ".aios/memo/derived", storage, "docs.jsonl"))), "\n")
			if len(docs) != 2 {
				t.Fatalf("expected 2 derived docs lines, got %d", len(docs))
			}
		})
	}
}

func TestStorageRebuildConfig(t *testing.T) {
	cases := []struct {
		kind     string
		wantExit int
		wantSub  string
	}{
		{"empty", 0, "Records: 0\n"},
		{"bad-config", 0, "Full rebuild complete: file\n"},
		{"invalid-selected-json", 1, "Malformed memo"},
		{"invalid-selected-normalization", 1, "memo scope must be one of"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			h := newHarness(t)
			switch tc.kind {
			case "bad-config":
				h.put(configPath, "{bad")
			case "invalid-selected-json":
				h.put(".aios/memo/file/events.jsonl", "{bad\n")
			case "invalid-selected-normalization":
				h.put(".aios/memo/file/events.jsonl", `{"text":"x","scope":"invalid"}`+"\n")
			}
			got := h.call("storage", "rebuild")
			if got.Exit != tc.wantExit {
				t.Fatalf("kind=%s got=%+v wantExit=%d", tc.kind, got, tc.wantExit)
			}
			if tc.wantExit == 0 {
				if !strings.Contains(got.Out, tc.wantSub) {
					t.Fatalf("kind=%s expected %q in stdout, got %+v", tc.kind, tc.wantSub, got)
				}
			} else if !strings.Contains(got.Err, tc.wantSub) {
				t.Fatalf("kind=%s expected %q in stderr, got %+v", tc.kind, tc.wantSub, got)
			}
			if tc.kind == "bad-config" && read(t, filepath.Join(h.root, configPath)) != "{bad" {
				t.Fatal("rebuild activated/repaired config")
			}
		})
	}
}
