//go:build windows

package clients_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/clients"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}

func TestNativeWindowsInventoryMatchesImmutableOriginalOnOwnedShims(t *testing.T) {
	box := t.TempDir()
	bin := filepath.Join(box, "bin")
	home := filepath.Join(box, "home")
	for _, dir := range []string{bin, home} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"claude.cmd", "codex.cmd", "pi.cmd"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("@exit /b 99\r\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"PATH=" + bin, "HOME=" + home, "USERPROFILE=" + home, "TEMP=" + box, "TMP=" + box}
	manager, err := adapter.New(adapter.Options{Env: env, Home: home, Cwd: box, NodePath: os.Getenv("AIOS_EXTERNAL_GUEST_NODE"), LockPath: filepath.Join(box, "source.lock")})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := manager.Inventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	spec := map[string]any{"platform": "win32", "home": home, "cwd": box, "nodePath": os.Getenv("AIOS_EXTERNAL_GUEST_NODE"), "lockPath": filepath.Join(box, "source.lock"), "env": map[string]string{"PATH": bin, "HOME": home, "USERPROFILE": home, "TEMP": box, "TMP": box}}
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := filepath.Abs("fixtures/oracle.mjs")
	if err != nil {
		t.Fatal(err)
	}
	var out, diagnostic bytes.Buffer
	child, err := process.StartOwned(context.Background(), process.Spec{Path: os.Getenv("AIOS_EXTERNAL_GUEST_NODE"), Args: []string{oracle}, Cwd: box, Env: os.Environ()}, io.NopCloser(bytes.NewReader(raw)), &out, &diagnostic)
	if err != nil {
		t.Fatal(err)
	}
	termination, err := child.Wait()
	if err != nil || !termination.OwnedTreeGone || !termination.ReadersJoined || !termination.InputJoined {
		t.Fatalf("original owner %v %+v %s", err, termination, diagnostic.String())
	}
	expected, err := v.Parse(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !v.Equal(actual, expected) {
		got, _ := actual.Encode("  ", false)
		want, _ := expected.Encode("  ", false)
		t.Fatalf("native inventory differs from original\ngot=%s\nwant=%s", got, want)
	}
}
