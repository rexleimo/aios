package parity

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func fixture(t *testing.T, storage string) *store.Store {
	t.Helper()
	root := t.TempDir()
	s, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_NO_WORKSPACE_REGISTRY": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(s.MemoRoot, "config.json"), `{"active":"`+storage+`"}`)
	return s
}

func put(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
