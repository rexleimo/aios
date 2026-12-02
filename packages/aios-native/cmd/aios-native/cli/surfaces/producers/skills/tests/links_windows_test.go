package skills_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	dirlink "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills/directory-link"
	"golang.org/x/sys/windows"
)

func createJunction(t *testing.T, sourceDir, targetDir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(targetDir), 0700); err != nil {
		t.Fatal(err)
	}
	if err := dirlink.Create(sourceDir, targetDir); err != nil {
		t.Fatalf("create junction %s -> %s: %v", targetDir, sourceDir, err)
	}
}
func assertJunction(t *testing.T, file string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Fatal("Windows junction qualification requires Windows")
	}
	p, e := windows.UTF16PtrFromString(file)
	if e != nil {
		t.Fatal(e)
	}
	h, e := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer windows.CloseHandle(h)
	var buf [16384]byte
	var n uint32
	if e = windows.DeviceIoControl(h, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], uint32(len(buf)), &n, nil); e != nil {
		t.Fatal(e)
	}
	if n < 8 || uint32(buf[0])|uint32(buf[1])<<8|uint32(buf[2])<<16|uint32(buf[3])<<24 != windows.IO_REPARSE_TAG_MOUNT_POINT {
		t.Fatalf("not a junction: %x", buf[:8])
	}
}
func TestWindowsNativeLinkIsJunctionAndUninstallKeepsSource(t *testing.T) {
	service, o, target, canonical := fixture(t, "example", false)
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	assertJunction(t, target)
	info, _ := os.Lstat(target)
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Lstat(target)
	if !info.ModTime().Equal(after.ModTime()) {
		t.Fatal("reused link was rewritten")
	}
	if err := service.Uninstall(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("junction remained", err)
	}
	if _, err := os.Stat(filepath.Join(canonical, "SKILL.md")); err != nil {
		t.Fatal("uninstall crossed junction into source", err)
	}
}
func TestWindowsLegacyGeneratedJunctionOwnedUninstall(t *testing.T) {
	service, o, target, canonical := fixture(t, "example", false)
	generated := filepath.Join(service.Root, ".codex/skills/example")
	createJunction(t, generated, target)
	assertJunction(t, target)
	if err := service.Uninstall(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("legacy generated link retained", err)
	}
	for _, p := range []string{canonical, generated} {
		if _, err := os.Stat(filepath.Join(p, "SKILL.md")); err != nil {
			t.Fatal("source removed", err)
		}
	}
}
func TestWindowsForceCopyPreservesUnrelatedJunction(t *testing.T) {
	service, o, target, _ := fixture(t, "example", false)
	user := filepath.Join(t.TempDir(), "user")
	put(t, filepath.Join(user, "note"), "private\n")
	createJunction(t, user, target)
	o.InstallMode = "copy"
	o.Force = true
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if err := service.Uninstall(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	assertJunction(t, target)
	if raw, err := os.ReadFile(filepath.Join(user, "note")); err != nil || string(raw) != "private\n" {
		t.Fatal("unmanaged target changed", err)
	}
}
func TestWindowsOverlayRequiresGeneratedSource(t *testing.T) {
	service, o, target, _ := fixture(t, "example", true)
	generated := filepath.Join(service.Root, ".codex/skills/example")
	if err := os.RemoveAll(generated); err != nil {
		t.Fatal(err)
	}
	if err := service.Install(context.Background(), o); err == nil {
		t.Fatal("missing generated overlay source accepted")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("failed link created target", err)
	}
	put(t, filepath.Join(generated, "SKILL.md"), "generated\n")
	if err := service.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	assertJunction(t, target)
	actual, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := os.Stat(generated)
	if err != nil || !os.SameFile(actual, expected) {
		t.Fatal("overlay link used wrong source", err)
	}
}
