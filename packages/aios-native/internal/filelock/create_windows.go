// Package filelock preserves native exclusive-create outcomes for file locks.
package filelock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

type nativeError struct{ status windows.NTStatus }

func (e *nativeError) Error() string {
	return fmt.Sprintf("%v (NTSTATUS 0x%08x)", e.status.Errno(), uint32(e.status))
}
func (e *nativeError) Unwrap() error { return e.status.Errno() }
func (e *nativeError) Is(target error) bool {
	status, ok := target.(windows.NTStatus)
	return ok && status == e.status
}

// Create uses FILE_CREATE, the native equivalent of CREATE_NEW/O_EXCL. Win32
// loses the distinction between STATUS_DELETE_PENDING and STATUS_ACCESS_DENIED;
// preserve NTSTATUS so lock contention never turns into a broad permission retry.
func Create(path string) (*os.File, error) {
	fail := func(err error) (*os.File, error) { return nil, &os.PathError{Op: "open", Path: path, Err: err} }
	if !filepath.IsAbs(path) {
		return fail(os.ErrInvalid)
	}
	name := strings.ReplaceAll(path, "/", `\`)
	switch {
	case strings.HasPrefix(name, `\\?\`):
		name = `\??\` + name[4:]
	case strings.HasPrefix(name, `\\`):
		name = `\??\UNC\` + name[2:]
	default:
		name = `\??\` + name
	}
	objectName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return fail(err)
	}
	attrs := windows.OBJECT_ATTRIBUTES{ObjectName: objectName, Attributes: windows.OBJ_CASE_INSENSITIVE}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var handle windows.Handle
	var iosb windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&handle, windows.FILE_GENERIC_WRITE, &attrs, &iosb, nil, windows.FILE_ATTRIBUTE_NORMAL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_CREATE,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_SYNCHRONOUS_IO_NONALERT|windows.FILE_OPEN_REPARSE_POINT, 0, 0)
	if err != nil {
		var status windows.NTStatus
		if errors.As(err, &status) {
			return fail(&nativeError{status})
		}
		return fail(err)
	}
	return os.NewFile(uintptr(handle), path), nil
}

func Busy(err error) bool {
	var native *nativeError
	if !errors.As(err, &native) {
		return errors.Is(err, os.ErrExist)
	}
	switch native.status {
	case windows.STATUS_OBJECT_NAME_COLLISION, windows.STATUS_SHARING_VIOLATION, windows.STATUS_DELETE_PENDING:
		return true
	default:
		return false
	}
}
