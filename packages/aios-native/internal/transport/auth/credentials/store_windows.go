//go:build windows

package credentials

import (
	"context"
	"errors"
	"os"
	"runtime"
	"time"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric         uint32 = 1
	credPersistLocalMachine uint32 = 2
)

var (
	advapi32DLL        = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadW      = advapi32DLL.NewProc("CredReadW")
	procCredWriteW     = advapi32DLL.NewProc("CredWriteW")
	procCredDeleteW    = advapi32DLL.NewProc("CredDeleteW")
	procCredEnumerateW = advapi32DLL.NewProc("CredEnumerateW")
	procCredFree       = advapi32DLL.NewProc("CredFree")
)

// winCredential matches Win32 CREDENTIALW from <wincred.h>.
type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// WindowsStore stores credentials in the current user's Windows Credential
// Manager via advapi32.dll (CredReadW/CredWriteW/CredDeleteW/CredEnumerateW).
type WindowsStore struct {
	prefix string
}

func newSystemStore() Store { return NewWindowsStore() }

func NewWindowsStore() *WindowsStore {
	return NewWindowsStoreWithPrefix(defaultServicePrefix)
}

func NewWindowsStoreWithPrefix(prefix string) *WindowsStore {
	return &WindowsStore{prefix: normalizePrefix(prefix)}
}

func newPlatformTestStore(prefix string) (Store, keyLister, bool) {
	store := NewWindowsStoreWithPrefix(prefix)
	return store, store, true
}

func (w *WindowsStore) Exists(ctx context.Context, key Key) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	target, err := encodeTarget(w.prefix, key)
	if err != nil {
		return false, err
	}
	cred, found, err := winCredRead(target)
	if err != nil || !found {
		return false, err
	}
	winCredFree(unsafe.Pointer(cred))
	return true, nil
}

func (w *WindowsStore) Read(ctx context.Context, key Key) (Value, error) {
	if err := ctx.Err(); err != nil {
		return Value{}, err
	}
	target, err := encodeTarget(w.prefix, key)
	if err != nil {
		return Value{}, err
	}
	cred, found, err := winCredRead(target)
	if err != nil || !found {
		return Value{}, err
	}
	defer winCredFree(unsafe.Pointer(cred))
	if cred.CredentialBlobSize == 0 || cred.CredentialBlob == nil {
		return Value{Text: "", Present: true}, nil
	}
	src := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	raw := make([]byte, len(src))
	copy(raw, src)
	defer clear(raw)
	if !utf8.Valid(raw) {
		return Value{}, ErrData
	}
	return Value{Text: Strip(string(raw)), Present: true}, nil
}

func (w *WindowsStore) Replace(ctx context.Context, key Key, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := encodeTarget(w.prefix, key)
	if err != nil {
		return err
	}
	if err := procCredWriteW.Find(); err != nil {
		return ErrUnavailable
	}
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return ErrFailed
	}
	userPtr, err := windows.UTF16PtrFromString(key.Account)
	if err != nil {
		return ErrFailed
	}
	blob := []byte(text)
	defer clear(blob)
	cred := winCredential{
		Type:       credTypeGeneric,
		TargetName: targetPtr,
		Persist:    credPersistLocalMachine,
		UserName:   userPtr,
	}
	if len(blob) > 0 {
		cred.CredentialBlobSize = uint32(len(blob))
		cred.CredentialBlob = &blob[0]
	}
	r1, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	runtime.KeepAlive(targetPtr)
	runtime.KeepAlive(userPtr)
	runtime.KeepAlive(blob)
	if r1 == 0 {
		return mapWinCredErr(callErr)
	}
	return nil
}

func (w *WindowsStore) Delete(ctx context.Context, key Key) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	target, err := encodeTarget(w.prefix, key)
	if err != nil {
		return false, err
	}
	if err := procCredDeleteW.Find(); err != nil {
		return false, ErrUnavailable
	}
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return false, ErrFailed
	}
	r1, _, callErr := procCredDeleteW.Call(uintptr(unsafe.Pointer(targetPtr)), uintptr(credTypeGeneric), 0)
	runtime.KeepAlive(targetPtr)
	if r1 == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return false, nil
		}
		return false, mapWinCredErr(callErr)
	}
	return true, nil
}

func (w *WindowsStore) List(ctx context.Context) ([]Key, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := procCredEnumerateW.Find(); err != nil {
		return nil, ErrUnavailable
	}
	filterPtr, err := windows.UTF16PtrFromString(w.prefix + "/*")
	if err != nil {
		return nil, ErrFailed
	}
	var count uint32
	var creds **winCredential
	r1, _, callErr := procCredEnumerateW.Call(
		uintptr(unsafe.Pointer(filterPtr)),
		0,
		uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&creds)),
	)
	runtime.KeepAlive(filterPtr)
	if r1 == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return nil, nil
		}
		return nil, mapWinCredErr(callErr)
	}
	defer winCredFree(unsafe.Pointer(creds))
	items := unsafe.Slice(creds, count)
	var keys []Key
	for _, item := range items {
		if item == nil || item.Type != credTypeGeneric || item.TargetName == nil {
			continue
		}
		target := windows.UTF16PtrToString(item.TargetName)
		if key, ok := decodeTarget(w.prefix, target); ok {
			keys = append(keys, key)
		}
	}
	sortKeys(keys)
	return keys, nil
}

func winCredRead(target string) (*winCredential, bool, error) {
	if err := procCredReadW.Find(); err != nil {
		return nil, false, ErrUnavailable
	}
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return nil, false, ErrFailed
	}
	var cred *winCredential
	r1, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	runtime.KeepAlive(targetPtr)
	if r1 == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return nil, false, nil
		}
		return nil, false, mapWinCredErr(callErr)
	}
	return cred, true, nil
}

func winCredFree(ptr unsafe.Pointer) {
	if ptr == nil {
		return
	}
	_, _, _ = procCredFree.Call(uintptr(ptr))
}

func mapWinCredErr(err error) error {
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return ErrDenied
	}
	if errors.Is(err, windows.ERROR_NO_SUCH_LOGON_SESSION) {
		return ErrUnavailable
	}
	return ErrFailed
}

func lockFile(ctx context.Context, f *os.File) error {
	const flags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	backoff := 2 * time.Millisecond
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var ol windows.Overlapped
		err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &ol)
		if err == nil {
			return nil
		}
		if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return err
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if backoff < 25*time.Millisecond {
			backoff *= 2
			if backoff > 25*time.Millisecond {
				backoff = 25 * time.Millisecond
			}
		}
	}
}

func unlockFile(f *os.File) error {
	var ol windows.Overlapped
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &ol)
}
