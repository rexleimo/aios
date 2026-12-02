//go:build windows

package clients_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		base := strings.ToLower(filepath.Base(os.Args[0]))
		switch {
		case strings.HasPrefix(base, "claude"):
			fmt.Println("1.2.3 (Claude Code)")
		case strings.HasPrefix(base, "codex"):
			fmt.Println("codex 0.45.0")
		case strings.HasPrefix(base, "pi"):
			os.Exit(99)
		}
		return
	}
	os.Exit(m.Run())
}

func TestNativeWindowsInventoryDiscoversOwnedBinariesAndIsolatesMissingClients(t *testing.T) {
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
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	selfBytes, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"claude.exe", "codex.exe", "pi.exe"} {
		if err := os.WriteFile(filepath.Join(bin, name), selfBytes, 0700); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{
		"PATH=" + bin,
		"HOME=" + home,
		"USERPROFILE=" + home,
		"TEMP=" + box,
		"TMP=" + box,
		"SystemRoot=" + os.Getenv("SystemRoot"),
	}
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
	type clientRow struct {
		ID                 string  `json:"id"`
		Installed          *bool   `json:"installed"`
		Version            *string `json:"version"`
		VersionStatus      string  `json:"versionStatus"`
		InventorySupported bool    `json:"inventorySupported"`
		Revision           string  `json:"revision"`
		Executable         *struct {
			Path string `json:"path"`
		} `json:"executable"`
		Source struct {
			Kind string `json:"kind"`
		} `json:"source"`
	}
	var rows []clientRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("decode inventory: %v\n%s", err, raw)
	}
	if len(rows) < 10 {
		t.Fatalf("expected full client inventory, got %d rows", len(rows))
	}
	byID := map[string]clientRow{}
	for _, row := range rows {
		byID[row.ID] = row
		if row.Revision == "" {
			t.Fatalf("client %s missing deterministic revision", row.ID)
		}
	}
	for _, tc := range []struct {
		id         string
		wantStatus string
		wantVer    string
	}{
		{"claude", "ok", "1.2.3"},
		{"codex", "ok", "0.45.0"},
		{"pi", "failed", ""},
	} {
		row, ok := byID[tc.id]
		if !ok {
			t.Fatalf("missing client %s", tc.id)
		}
		if row.Installed == nil || !*row.Installed || !row.InventorySupported {
			t.Fatalf("client %s expected installed & inventorySupported: %+v", tc.id, row)
		}
		if row.Executable == nil || !strings.EqualFold(row.Executable.Path, filepath.Join(bin, tc.id+".exe")) {
			t.Fatalf("client %s executable mismatch: %+v", tc.id, row.Executable)
		}
		if row.VersionStatus != tc.wantStatus {
			t.Fatalf("client %s versionStatus=%q want %q", tc.id, row.VersionStatus, tc.wantStatus)
		}
		gotVer := ""
		if row.Version != nil {
			gotVer = *row.Version
		}
		if gotVer != tc.wantVer {
			t.Fatalf("client %s version=%q want %q", tc.id, gotVer, tc.wantVer)
		}
	}
	for _, missing := range []string{"gemini", "opencode", "hermes", "grok", "workbuddy", "zcode", "qoder"} {
		row, ok := byID[missing]
		if !ok || row.Installed == nil || *row.Installed || row.VersionStatus != "missing" || row.Source.Kind != "missing" {
			t.Fatalf("unshimmed client %s leaked or misreported: %+v", missing, row)
		}
	}
}
