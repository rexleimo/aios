package lifecycle_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
func runtimeFixture(t *testing.T, root string) disk.NativeRuntime {
	t.Helper()
	raw := []byte("fixture authenticated native executable\n")
	hash := sha256.Sum256(raw)
	target := filepath.Join(root, "dist/native/win32-x64")
	put(t, target, "aios-native.exe", string(raw))
	manifest := map[string]any{"schemaVersion": 1, "runtime": "aios-native", "platform": "win32", "arch": "x64", "services": []string{"shell"}, "commands": []string{"cli"}, "binarySha256": hex.EncodeToString(hash[:])}
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	put(t, target, "capabilities.json", string(encoded))
	return disk.NativeRuntime{Platform: "win32", Arch: "x64"}
}
func replacementFixture(t *testing.T) (d.Replacement, d.Service) {
	t.Helper()
	base := t.TempDir()
	request := d.Replacement{Install: filepath.Join(base, "install"), Staged: filepath.Join(base, "stage"), Retired: filepath.Join(base, "retired")}
	put(t, request.Install, ".aios/memo/file/events.jsonl", "{\"id\":\"original\"}\n")
	put(t, request.Install, "config/browser-profiles.json", "{\"profile\":\"fixture\"}\n")
	artifact := runtimeFixture(t, request.Staged)
	return request, d.Service{Files: disk.Store{}, Artifacts: artifact}
}
