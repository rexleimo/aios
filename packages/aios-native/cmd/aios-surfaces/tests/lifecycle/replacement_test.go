package lifecycle_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	disk "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

type faultFiles struct {
	disk.Store
	rename func(string, string) error
	copy   func(string, string) error
	remove func(string) error
}

func (f faultFiles) Rename(ctx context.Context, a, b string) error {
	if f.rename != nil {
		return f.rename(a, b)
	}
	return f.Store.Rename(ctx, a, b)
}
func (f faultFiles) Copy(ctx context.Context, a, b string) error {
	if f.copy != nil {
		return f.copy(a, b)
	}
	return f.Store.Copy(ctx, a, b)
}
func (f faultFiles) Remove(ctx context.Context, a string) error {
	if f.remove != nil {
		return f.remove(a)
	}
	return f.Store.Remove(ctx, a)
}

type postFault struct{}

func (postFault) Apply(context.Context, string) error { return errors.New("EIO") }
func TestReplacement(t *testing.T) {
	t.Run("INSTALL-RESTORE-RETAIN", func(t *testing.T) {
		request, s := replacementFixture(t)
		original := identity(t, request.Install)
		removed := false
		s.Files = faultFiles{copy: func(a, b string) error {
			if strings.HasSuffix(a, "browser-profiles.json") {
				return errors.New("EACCES")
			}
			return (disk.Store{}).Copy(context.Background(), a, b)
		}, remove: func(string) error { removed = true; return nil }}
		out, err := s.Replace(context.Background(), request)
		if err == nil || !strings.Contains(err.Error(), "EACCES") {
			t.Fatal(err)
		}
		if out.RestoreComplete || out.CleanupEligible || removed || !reflect.DeepEqual(original, identity(t, request.Retired)) {
			t.Fatalf("recovery lost %+v", out)
		}
	})
	t.Run("INSTALL-RESTORE-SUCCESS", func(t *testing.T) {
		request, s := replacementFixture(t)
		foreign := filepath.Join(filepath.Dir(request.Install), "retired-foreign")
		put(t, foreign, "keep", "foreign")
		before := identity(t, foreign)
		out, err := s.Replace(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		if !out.RestoreComplete || !out.CleanupEligible || out.Phase != "complete" {
			t.Fatal(out)
		}
		if got := read(t, filepath.Join(request.Install, ".aios/memo/file/events.jsonl")); got != "{\"id\":\"original\"}\n" {
			t.Fatal(got)
		}
		if got := read(t, filepath.Join(request.Install, "config/browser-profiles.json")); got != "{\"profile\":\"fixture\"}\n" {
			t.Fatal(got)
		}
		absent(t, request.Retired)
		if !reflect.DeepEqual(before, identity(t, foreign)) {
			t.Fatal("foreign retired changed")
		}
	})
	t.Run("INSTALL-CROSS-VOLUME-PARTIAL", func(t *testing.T) {
		request, s := replacementFixture(t)
		original := identity(t, request.Install)
		s.Files = faultFiles{rename: func(a, b string) error {
			if a == request.Staged {
				return syscall.EXDEV
			}
			return os.Rename(a, b)
		}, copy: func(a, b string) error { put(t, b, "partial", "123456789"); return errors.New("EIO") }}
		out, err := s.Replace(context.Background(), request)
		if err == nil || !out.PartialNewTree || out.AtomicSwap || out.CleanupEligible {
			t.Fatalf("partial outcome %+v %v", out, err)
		}
		if !reflect.DeepEqual(original, identity(t, request.Retired)) {
			t.Fatal("original lost")
		}
	})
	t.Run("INSTALL-CWD-HOLDER", func(t *testing.T) {
		request, s := replacementFixture(t)
		original := identity(t, request.Install)
		s.Files = faultFiles{rename: func(string, string) error { return syscall.EPERM }}
		err := s.Retire(context.Background(), request.Install, request.Retired)
		if err == nil || !reflect.DeepEqual(original, identity(t, request.Install)) {
			t.Fatalf("holder %v", err)
		}
		absent(t, request.Retired)
	})
	t.Run("UPDATE-POST-FAILURE", func(t *testing.T) {
		request, s := replacementFixture(t)
		s.Post = postFault{}
		out, err := s.Replace(context.Background(), request)
		if err == nil || err.Error() != "EIO" || out.Phase != "post-install" {
			t.Fatalf("%+v %v", out, err)
		}
		if read(t, filepath.Join(request.Install, ".aios/memo/file/events.jsonl")) != "{\"id\":\"original\"}\n" {
			t.Fatal("post failure rolled back user data")
		}
	})
	t.Run("INSTALL-READBACK-FAULT", func(t *testing.T) {
		root := t.TempDir()
		retired := filepath.Join(root, "retired")
		install := filepath.Join(root, "new")
		file := put(t, retired, ".aios/synthetic", "original\n")
		put(t, install, ".aios/synthetic", "partial\n")
		s := d.Service{Files: disk.Store{}}
		err := s.VerifyRestore(context.Background(), retired, install)
		if err == nil || !strings.Contains(err.Error(), "readback mismatch") || read(t, file) != "original\n" {
			t.Fatalf("readback %v", err)
		}
	})
	t.Run("INSTALL-CLEANUP-WARNING", func(t *testing.T) {
		request, s := replacementFixture(t)
		own := request.Retired
		foreign := filepath.Join(filepath.Dir(own), "retired-foreign")
		put(t, foreign, "keep", "foreign")
		s.Files = faultFiles{remove: func(file string) error {
			if file != own {
				t.Fatal("foreign cleanup")
			}
			return errors.New("EACCES")
		}}
		out, err := s.Replace(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		if out.CleanupWarning == "" || out.Retired != own {
			t.Fatal(out)
		}
		if read(t, filepath.Join(foreign, "keep")) != "foreign" {
			t.Fatal("foreign changed")
		}
	})
	t.Run("cleanup-cannot-be-authorized-by-public-booleans", func(t *testing.T) {
		root := t.TempDir()
		put(t, root, "keep", "foreign")
		s := d.Service{Files: disk.Store{}}
		s.Finalize(context.Background(), d.Outcome{Retired: root, RestoreComplete: true, CleanupEligible: true})
		if read(t, filepath.Join(root, "keep")) != "foreign" {
			t.Fatal("forged cleanup proof accepted")
		}
	})
}
func TestPreserveDeclared(t *testing.T) {
	t.Run("INSTALL-DECLARED-PRESERVE-LIST", func(t *testing.T) {
		root := t.TempDir()
		retired := filepath.Join(root, "retired")
		install := filepath.Join(root, "new")
		rows := map[string]string{".aios/synthetic": "a", ".browser-profiles/synthetic": "b", "mcp-server/.browser-profiles/synthetic": "c", "config/browser-profiles.json": "{\"fixture\":true}"}
		for name, raw := range rows {
			put(t, retired, name, raw)
		}
		put(t, retired, "config/not-preserved.json", "{\"user\":1}")
		before := identity(t, retired)
		s := d.Service{Files: disk.Store{}}
		if err := s.RestorePreserved(context.Background(), retired, install); err != nil {
			t.Fatal(err)
		}
		for name, raw := range rows {
			if read(t, filepath.Join(install, name)) != raw {
				t.Fatal(name)
			}
		}
		absent(t, filepath.Join(install, "config/not-preserved.json"))
		if !reflect.DeepEqual(before, identity(t, retired)) {
			t.Fatal("original recovery moved away")
		}
	})
}
