package privacy_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	directorylink "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills/directory-link"
	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	private "github.com/rexleimo/aios/packages/aios-native/internal/transport/filesystem"
	"golang.org/x/sys/windows"
)

func inspectPrivate(t *testing.T, file string) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(name, windows.READ_CONTROL, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := windows.CloseHandle(handle); err != nil {
			t.Fatal(err)
		}
	}()
	sd, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := sd.Owner()
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if control&windows.SE_DACL_PROTECTED == 0 || owner == nil || !owner.Equals(user.User.Sid) || acl == nil || acl.AceCount != 1 {
		t.Fatalf("file did not retain canonical owner/protected one-ACE DACL: %s", file)
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(acl, 0, &ace); err != nil {
		t.Fatal(err)
	}
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags != 0 || uint32(ace.Mask) != 0x1f01ff || !(*windows.SID)(unsafe.Pointer(&ace.SidStart)).Equals(user.User.Sid) {
		t.Fatal("private file granted an unexpected ACE")
	}
}

type guardedInput struct {
	t      *testing.T
	file   string
	reader io.Reader
	reads  int
}

func (r *guardedInput) Read(raw []byte) (int, error) {
	if r.reads == 0 {
		inspectPrivate(r.t, r.file)
		if err := os.Rename(r.file, r.file+".replaced"); err == nil {
			r.t.Fatal("writer released original file identity before reading input")
		}
	}
	r.reads++
	return r.reader.Read(raw)
}

type rejectedInput struct{ reads int }

func (r *rejectedInput) Read([]byte) (int, error) {
	r.reads++
	return 0, errors.New("input must not be consumed")
}

type partialInput struct{}

func (partialInput) Read(raw []byte) (int, error) {
	return copy(raw, "partial"), errors.New("owned synthetic read failure")
}

func TestActualCanonicalPrivateWriterBeforeInputAndFailureRetention(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "private.json")
	input := &guardedInput{t: t, file: file, reader: bytes.NewBufferString("synthetic private payload")}
	result, err := private.WriteExclusive(file, input)
	if err != nil || !result.Private || result.SchemaVersion != 1 || result.Bytes != 25 || input.reads == 0 {
		t.Fatal(result, err, input.reads)
	}
	inspectPrivate(t, file)
	refused := &rejectedInput{}
	if result, err := private.WriteExclusive(file, refused); err == nil || result.Private || refused.reads != 0 {
		t.Fatal("exclusive refusal consumed input", result, err, refused.reads)
	}
	before, err := os.ReadFile(file)
	if err != nil || string(before) != "synthetic private payload" {
		t.Fatal("existing target changed", err)
	}
	partial := filepath.Join(root, "partial.json")
	result, err = private.WriteExclusive(partial, partialInput{})
	if err == nil || result.Private {
		t.Fatal("failed write became success", result, err)
	}
	data, readErr := os.ReadFile(partial)
	if readErr != nil || string(data) != "partial" {
		t.Fatal("canonical failure removed pathname or lost actual partial bytes", readErr)
	}
	inspectPrivate(t, partial)
}

func TestConfigurationCommitAndBackupActuallyPrivate(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "config.json")
	original := []byte("{\"old\":true}\n")
	if err := os.WriteFile(file, original, 0644); err != nil {
		t.Fatal(err)
	}
	store := adapter.ConfigurationStore{}
	snapshot, err := store.Snapshot(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := store.Commit(context.Background(), c.CommitRequest{Original: snapshot, Text: []byte("{\"new\":true}\n")})
	if err != nil || !actual.Written || actual.BackupPath == "" {
		t.Fatal(actual, err)
	}
	inspectPrivate(t, file)
	inspectPrivate(t, actual.BackupPath)
	backup, err := os.ReadFile(actual.BackupPath)
	if err != nil || !bytes.Equal(backup, original) {
		t.Fatal("backup bytes changed", err)
	}
	current, err := store.Snapshot(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	refused, err := store.Commit(context.Background(), c.CommitRequest{Original: current, Text: []byte("uncommitted"), CheckRevision: func(context.Context) (bool, error) { return false, nil }})
	if err != nil || refused.Written {
		t.Fatal(refused, err)
	}
	inspectPrivate(t, refused.BackupPath)
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(after, current.Raw) {
		t.Fatal("failed revision changed config", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".tmp" {
			t.Fatal("ordinary complete owned temporary was retained after revision refusal")
		}
	}
}

func TestCanonicalWriterRejectsWindowsNamespaceBeforeInput(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{filepath.Join(root, "secret:stream"), filepath.Join(root, "NUL"), `\\.\NUL`, `\\server\share\private.json`} {
		input := &rejectedInput{}
		result, err := private.WriteExclusive(file, input)
		if err == nil || result.Private || input.reads != 0 {
			t.Fatalf("namespace accepted: %q result=%+v error=%v reads=%d", file, result, err, input.reads)
		}
	}
	actual, link := filepath.Join(root, "actual"), filepath.Join(root, "link")
	if err := os.Mkdir(actual, 0700); err != nil {
		t.Fatal(err)
	}
	if err := directorylink.Create(actual, link); err != nil {
		t.Fatalf("actual reparse fixture unavailable: %v", err)
	}
	input := &rejectedInput{}
	if result, err := private.WriteExclusive(filepath.Join(link, "private.json"), input); err == nil || result.Private || input.reads != 0 {
		t.Fatal("reparse parent accepted", result, err, input.reads)
	}
}

func TestCanonicalPrivateWritesCloseAllNativeHandles(t *testing.T) {
	getCount := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount")
	count := func() uint32 {
		var n uint32
		ok, _, err := getCount.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&n)))
		if ok == 0 {
			t.Fatal(err)
		}
		return n
	}
	root := t.TempDir()
	write := func(name string) {
		result, err := private.WriteExclusive(filepath.Join(root, name), bytes.NewReader([]byte("owned")))
		if err != nil || !result.Private {
			t.Fatal(result, err)
		}
	}
	write("warmup")
	before := count()
	for n := 0; n < 32; n++ {
		write(filepath.Base(t.TempDir()) + ".private")
	}
	after := count()
	if before != after {
		t.Fatalf("native handles leaked: before=%d after=%d", before, after)
	}
}
