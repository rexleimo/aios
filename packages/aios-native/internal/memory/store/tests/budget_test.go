package store_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreSourceBudgets(t *testing.T) {
	root, err := filepath.Abs("../../../../../..")
	if err != nil {
		t.Fatal(err)
	}
	const (
		maxEntries = 8
		maxLines   = 400
	)
	for _, rel := range []string{
		"packages/aios-native/internal/memory/store",
		"packages/aios-native/internal/filelock",
	} {
		base := filepath.Join(root, filepath.FromSlash(rel))
		err := filepath.WalkDir(base, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				entries, err := os.ReadDir(path)
				if err != nil {
					return err
				}
				if len(entries) > maxEntries {
					relDir, _ := filepath.Rel(root, path)
					t.Errorf("directory %s has %d entries (max %d)", filepath.ToSlash(relDir), len(entries), maxEntries)
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if ext != ".go" && ext != ".mjs" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			lines := bytes.Count(data, []byte{'\n'})
			if len(data) > 0 && data[len(data)-1] != '\n' {
				lines++
			}
			if lines > maxLines {
				relFile, _ := filepath.Rel(root, path)
				t.Errorf("file %s has %d lines (max %d)", filepath.ToSlash(relFile), lines, maxLines)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
