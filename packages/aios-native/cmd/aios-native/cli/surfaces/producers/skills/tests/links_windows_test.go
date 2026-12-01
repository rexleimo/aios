package skills_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	s "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
	"golang.org/x/sys/windows"
)

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func source(t *testing.T, q map[string]any) map[string]any {
	t.Helper()
	node, root := os.Getenv("LIFECYCLE_ORACLE_NODE"), os.Getenv("INIT_ORACLE_ROOT")
	if node == "" || root == "" {
		t.Fatal("frozen source oracle missing")
	}
	input := filepath.Join(t.TempDir(), "input.json")
	raw, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	put(t, input, string(raw))
	script, err := filepath.Abs("oracle.mjs")
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	child, err := native.StartOwned(context.Background(), native.Spec{Path: node, Args: []string{script, root, input}, Env: os.Environ()}, nil, &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	r, e := child.Wait()
	closeErr := child.Close()
	if e != nil || closeErr != nil || r.ChildExit != 0 || !r.InputJoined || !r.ReadersJoined || !r.OwnedTreeGone || r.CleanupError != nil {
		t.Fatalf("oracle child failure %+v %v %v %s", r, e, closeErr, stderr.String())
	}
	var reply map[string]any
	if err = json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatal(err, out.String())
	}
	if reply["error"] != nil && q["allowError"] != true {
		t.Fatalf("original source error: %+v", reply)
	}
	return reply
}
func fixture(t *testing.T, name string, overlay bool) (s.Service, l.Options, string, string) {
	t.Helper()
	base := t.TempDir()
	install, project, home := filepath.Join(base, "runtime space 中文"), filepath.Join(base, "project"), filepath.Join(base, "home")
	manifest := `{"generatedRoots":{"codex":".codex/skills"},"skills":[{"relativeSkillPath":"` + name + `","installCatalogName":"` + name + `","repoTargets":["codex"],"clients":["codex"],"scopes":["global","project"]}]}`
	put(t, filepath.Join(install, "config/skills-sync-manifest.json"), manifest)
	put(t, filepath.Join(install, "skill-sources", name, "SKILL.md"), "---\nname: "+name+"\n---\ncanonical\n")
	put(t, filepath.Join(install, ".codex/skills", name, "SKILL.md"), "generated\n")
	if overlay {
		put(t, filepath.Join(install, "skill-sources", name, "clients/codex/SKILL.md"), "overlay\n")
	}
	service := s.Service{Root: install, Project: project, Home: home, Homes: map[string]string{"codex": filepath.Join(home, ".codex")}}
	return service, l.Options{Client: "codex", Scope: "project", InstallMode: "link"}, filepath.Join(project, ".codex/skills", name), filepath.Join(install, "skill-sources", name)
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
	source(t, map[string]any{"operation": "junction", "source": generated, "target": target})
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
	source(t, map[string]any{"operation": "junction", "source": user, "target": target})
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
