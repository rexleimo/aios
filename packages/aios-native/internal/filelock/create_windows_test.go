package filelock_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"golang.org/x/sys/windows"
)

const foreignMetadata = "{\"schemaVersion\":1,\"lockId\":\"foreign-owner\",\"pid\":42,\"acquiredAt\":\"2026-01-01T00:00:00.000Z\"}\n"

func pendingLock(t *testing.T, timeout time.Duration) (*store.Store, func()) {
	t.Helper()
	s, err := store.Open(store.Config{Workspace: t.TempDir(), Env: map[string]string{"AIOS_NO_WORKSPACE_REGISTRY": "1"}, LockTimeout: timeout, PollInterval: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.MemoRoot, ".locks", "canonical-events.lock")
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte(foreignMetadata), 0644); err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.DELETE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	close := func() {
		if !closed {
			closed = true
			buffer := make([]byte, len(foreignMetadata)+1)
			var n uint32
			if err := windows.ReadFile(handle, buffer, &n, nil); err != nil || string(buffer[:n]) != foreignMetadata {
				t.Errorf("foreign lock contents changed before final close: %q, %v", buffer[:n], err)
			}
			if err := windows.CloseHandle(handle); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(close)
	deleteFile := byte(1)
	if err = windows.SetFileInformationByHandle(handle, windows.FileDispositionInfo, &deleteFile, 1); err != nil {
		t.Fatal(err)
	}
	// Keep the actual deleting handle alive: this is the Windows lifecycle that
	// CreateFile collapses to ERROR_ACCESS_DENIED, not a synthetic error stub.
	unexpected, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if unexpected != nil {
		_ = unexpected.Close()
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Fatalf("expected Win32 delete-pending denial, got %v", err)
	}
	t.Logf("Win32 exclusive create during pending delete: %v", err)
	var iosb windows.IO_STATUS_BLOCK
	ntName, err := windows.NewNTUnicodeString(`\??\` + path)
	if err != nil {
		t.Fatal(err)
	}
	attrs := windows.OBJECT_ATTRIBUTES{ObjectName: ntName, Attributes: windows.OBJ_CASE_INSENSITIVE}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var probe windows.Handle
	err = windows.NtCreateFile(&probe, windows.FILE_GENERIC_WRITE, &attrs, &iosb, nil, windows.FILE_ATTRIBUTE_NORMAL, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_CREATE, windows.FILE_NON_DIRECTORY_FILE|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if probe != 0 && probe != windows.InvalidHandle {
		_ = windows.CloseHandle(probe)
	}
	if !errors.Is(err, windows.STATUS_DELETE_PENDING) {
		t.Fatalf("underlying NT status: %v", err)
	}
	t.Logf("Native exclusive create during pending delete: 0x%08x", uint32(windows.STATUS_DELETE_PENDING))
	return s, close
}

func TestDeletePendingWaitsForFinalClose(t *testing.T) {
	s, release := pendingLock(t, 2*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := s.Append(ctx, map[string]any{"text": "after pending delete"}); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("append must wait for pending deletion, returned %v", err)
	case <-time.After(40 * time.Millisecond):
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	rows, err := s.Collect(ctx, "file", "default")
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
}

func TestDeletePendingRespectsTimeoutAndCancellation(t *testing.T) {
	s, _ := pendingLock(t, 40*time.Millisecond)
	_, err := s.Append(context.Background(), map[string]any{"text": "timeout"})
	var coded *store.Error
	if !errors.As(err, &coded) || coded.Code != "AIOS_MEMO_STORAGE_LOCK_TIMEOUT" {
		t.Fatalf("expected bounded lock timeout, got %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err = s.Append(ctx, map[string]any{"text": "cancelled"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	rows, err := s.Collect(context.Background(), "file", "")
	if err != nil || len(rows) != 0 {
		t.Fatal("pending lock admitted a write", rows, err)
	}
}

func TestRealPermissionDenialIsNotRetried(t *testing.T) {
	s, err := store.Open(store.Config{Workspace: t.TempDir(), Env: map[string]string{"AIOS_NO_WORKSPACE_REGISTRY": "1"}, LockTimeout: 10 * time.Second, PollInterval: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(s.MemoRoot, ".locks")
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	original, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	originalACL, _, err := original.DACL()
	if err != nil {
		t.Fatal(err)
	}
	// 0x2 is FILE_ADD_FILE (write data), denied only in this temporary
	// directory; existing directory traversal and restoring ACL remain allowed.
	restricted, err := windows.SecurityDescriptorFromString("D:(D;;0x00000002;;;WD)(A;;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := restricted.DACL()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, originalACL, nil); err != nil {
			t.Error(err)
		}
	})
	if err = windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err = s.Append(ctx, map[string]any{"text": "denied by actual ACL"})
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) || !errors.Is(err, windows.STATUS_ACCESS_DENIED) {
		t.Fatalf("permanent ACL denial must fail immediately, got %v", err)
	}
	if ctx.Err() != nil {
		t.Fatal("permission error was retried until cancellation")
	}
}

func TestJavaScriptDeletePendingErrorCode(t *testing.T) {
	s, _ := pendingLock(t, time.Second)
	request := map[string]any{"action": "append", "workspaceRoot": s.WorkspaceRoot, "storage": "file", "text": "JS while pending", "env": map[string]string{"AIOS_NO_WORKSPACE_REGISTRY": "1"}, "lockOptions": map[string]any{"timeoutMs": 40, "pollMs": 1}}
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("..", "memory", "store", "tests", "oracle.mjs"))
	cmd.Stdin = bytes.NewReader(append(data, '\n'))
	output, runErr := cmd.CombinedOutput()
	var response struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err = json.Unmarshal(bytes.TrimSpace(output), &response); err != nil {
		t.Fatalf("JS oracle: %v: %s", runErr, output)
	}
	// The unchanged reference retries only EEXIST. Record the actual mapping
	// rather than assuming its Win32 error conversion equals Go's conversion.
	t.Logf("unchanged JS reference delete-pending result: %s", output)
	if runErr == nil || response.Error.Code != "EPERM" {
		t.Fatalf("unexpected unchanged JS error mapping: %s", output)
	}
}
