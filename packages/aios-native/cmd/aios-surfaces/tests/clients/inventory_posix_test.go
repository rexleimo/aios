//go:build !windows

package clients_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/clients"
)

func TestNativePosixInventoryIsolatesMissingClients(t *testing.T) {
	box, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(box, "bin")
	home := filepath.Join(box, "home")
	for _, dir := range []string{bin, home} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"PATH=" + bin, "HOME=" + home, "TMPDIR=" + box}
	manager, err := adapter.New(adapter.Options{Env: env, Home: home, Cwd: box, LockPath: filepath.Join(box, "source.lock")})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := manager.Inventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := actual.Encode("  ", false)
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ID            string `json:"id"`
		Installed     *bool  `json:"installed"`
		VersionStatus string `json:"versionStatus"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("decode inventory: %v", err)
	}
	if len(rows) < 10 {
		t.Fatalf("expected full client inventory, got %d rows", len(rows))
	}
	for _, row := range rows {
		if row.Installed == nil || *row.Installed || row.VersionStatus != "missing" {
			t.Fatalf("client %s unexpectedly present in isolated empty PATH: %+v", row.ID, row)
		}
	}
}
