package lifecycle_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	disk "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

func put(t *testing.T, root, relative, text string) string {
	t.Helper()
	file := filepath.Join(root, relative)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0700); err != nil {
		t.Fatal(err)
	}
	return file
}
func read(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func absent(t *testing.T, file string) {
	t.Helper()
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Fatalf("wanted absent %s: %v", file, err)
	}
}
func identity(t *testing.T, root string) []d.File {
	t.Helper()
	rows, err := (disk.Store{}).Inventory(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}
