package filesystem

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type failingInput struct{ err error }

func (r failingInput) Read([]byte) (int, error) { return 0, r.err }

type inputFunc func([]byte) (int, error)

func (f inputFunc) Read(p []byte) (int, error) { return f(p) }

func TestPartialFailureNeverUnlinksReplacement(t *testing.T) {
	file := filepath.Join(t.TempDir(), "partial")
	failure := errors.New("injected after creation")
	reader := inputFunc(func(p []byte) (int, error) {
		if runtime.GOOS == "windows" {
			if err := os.Remove(file); err == nil {
				t.Fatal("live exclusive file allowed name replacement")
			}
		} else {
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("foreign replacement"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return copy(p, []byte("owned partial bytes")), failure
	})
	result, err := WriteExclusive(file, reader)
	if !errors.Is(err, failure) || result.Private {
		t.Fatal("partial error became success")
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("failed write removed no-longer-owned name")
	}
	want := "foreign replacement"
	if runtime.GOOS == "windows" {
		want = "owned partial bytes"
	}
	if string(got) != want {
		t.Fatal("failed write changed replacement")
	}
}

func TestPrivateExclusiveBytesAndCollision(t *testing.T) {
	file := filepath.Join(t.TempDir(), "backup")
	want := []byte("exact\x00\xff\r\nprivate bytes")
	result, err := WriteExclusive(file, bytes.NewReader(want))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Private || result.Bytes != int64(len(want)) {
		t.Fatal("invalid success metadata")
	}
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && before.Mode().Perm() != 0o600 {
		t.Fatal("POSIX privacy mode changed")
	}
	if _, err := WriteExclusive(file, failingInput{errors.New("must never read collision input")}); !errors.Is(err, os.ErrExist) {
		t.Fatal("exclusive collision not preserved")
	}
	got, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("collision changed exact original bytes")
	}
	after, err := os.Stat(file)
	if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
		t.Fatal("collision changed original identity or mode")
	}
}

func TestPrivateRefusalsAndInputFailure(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"relative-backup", filepath.Join(dir, "missing", "backup"), dir} {
		if _, err := WriteExclusive(file, failingInput{errors.New("unread")}); err == nil {
			t.Fatal("invalid target accepted")
		}
	}
	want := errors.New("injected input failure")
	file := filepath.Join(dir, "incomplete")
	if result, err := WriteExclusive(file, failingInput{want}); !errors.Is(err, want) || result.Private {
		t.Fatal("input error became successful backup")
	}
	info, err := os.Stat(file)
	if err != nil || info.Size() != 0 {
		t.Fatal("owned failed input should retain empty file without name cleanup")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatal("partial POSIX file is not private")
	}
}

func TestLinkCollisionDoesNotTouchTarget(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "original"), filepath.Join(dir, "link")
	if err := os.WriteFile(target, []byte("external"), 0o644); err != nil {
		t.Fatal(err)
	}
	makeLink := os.Symlink
	if runtime.GOOS == "windows" {
		makeLink = os.Link
	}
	if err := makeLink(target, link); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := WriteExclusive(link, bytes.NewReader([]byte("must not write"))); err == nil {
		t.Fatal("link collision accepted")
	}
	got, err := os.ReadFile(target)
	after, statErr := os.Stat(target)
	if err != nil || statErr != nil || string(got) != "external" || !os.SameFile(before, after) || before.Mode() != after.Mode() {
		t.Fatal("link target changed")
	}
}

var _ io.Reader = failingInput{}

func TestExactUnicodeAndHostileNames(t *testing.T) {
	dir := t.TempDir()
	referenceDir := t.TempDir()
	names := []string{"é space ' & ; (backup) 🔒", "e\u0301 space ' & ; (backup) 🔒"}
	created := map[string]string{}
	for _, name := range names {
		file := filepath.Join(dir, name)
		reference, refErr := os.OpenFile(filepath.Join(referenceDir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		_, writeErr := WriteExclusive(file, bytes.NewReader([]byte(name)))
		if errors.Is(refErr, os.ErrExist) {
			// Some filesystems treat canonically equivalent names as the same entry.
			if !errors.Is(writeErr, os.ErrExist) {
				t.Fatalf("expected exclusive collision for %q, got %v", name, writeErr)
			}
			continue
		}
		if refErr != nil {
			t.Fatal(refErr)
		}
		if err := errors.Join(reference.Close(), writeErr); err != nil {
			t.Fatal(err)
		}
		created[file] = name
	}
	for file, name := range created {
		got, err := os.ReadFile(file)
		if err != nil || string(got) != name {
			t.Fatal("Unicode filename or exact bytes changed")
		}
	}
	want, err := os.ReadDir(referenceDir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(want) {
		t.Fatal("Unicode filenames differ from native exclusive creation")
	}
	for i, entry := range entries {
		if entry.Name() != want[i].Name() {
			t.Fatalf("path silently changed from %q to %q", want[i].Name(), entry.Name())
		}
	}
}

func TestPostWriteIdentityCannotApproveReplacement(t *testing.T) {
	file := filepath.Join(t.TempDir(), "identity")
	reader := inputFunc(func(p []byte) (int, error) {
		removeErr := os.Remove(file)
		if runtime.GOOS == "windows" {
			if removeErr == nil {
				t.Fatal("live protected handle permitted deletion")
			}
		} else {
			if removeErr != nil {
				t.Fatal(removeErr)
			}
			if err := os.WriteFile(file, []byte("unexpected replacement"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return copy(p, []byte("owned bytes")), io.EOF
	})
	result, err := WriteExclusive(file, reader)
	if runtime.GOOS == "windows" {
		if err != nil || !result.Private {
			t.Fatal("pinned original identity failed")
		}
	} else if err == nil || result.Private {
		t.Fatal("unexpected path replacement became success")
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("identity refusal removed replacement")
	}
	want := "unexpected replacement"
	if runtime.GOOS == "windows" {
		want = "owned bytes"
	}
	if string(got) != want {
		t.Fatal("post-write identity barrier changed foreign bytes")
	}
}

func TestZeroSuffixedDeviceParents(t *testing.T) {
	for _, name := range []string{"COM0", "LPT0"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), name)
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "backup")
			want := []byte("exact private\x00\xff")
			result, err := WriteExclusive(file, bytes.NewReader(want))
			if err != nil || !result.Private || result.Bytes != int64(len(want)) {
				t.Fatal("legal zero-suffixed device-like parent refused")
			}
			got, err := os.ReadFile(file)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatal("legal parent changed bytes")
			}
			info, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
				t.Fatal("legal parent lost POSIX privacy")
			}
		})
	}
}
