package nativesource_test

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sources are immutable canonical data. Tests never execute the archived Node programs.
func original(t *testing.T) oracleResults {
	t.Helper()
	file, err := os.Open("testdata/canonical-source.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	archive, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	var source struct {
		Rows []struct{ Path, SHA256, Base64 string }
	}
	if err = json.Unmarshal(archive, &source); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for _, row := range source.Rows {
		relative := filepath.FromSlash(row.Path)
		if filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			t.Fatal("invalid frozen source path")
		}
		body, err := base64.StdEncoding.DecodeString(row.Base64)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(body)
		if hex.EncodeToString(digest[:]) != row.SHA256 {
			t.Fatal("frozen source digest mismatch")
		}
		target := filepath.Join(root, relative)
		if err = os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(target, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile("testdata/original-node.json")
	if err != nil {
		t.Fatal(err)
	}
	var out oracleResults
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	// Root is an input parameter, not part of the producer byte contract.
	before, _ := json.Marshal(out.Root)
	after, _ := json.Marshal(root)
	raw = bytes.ReplaceAll(raw, before[1:len(before)-1], after[1:len(after)-1])
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
