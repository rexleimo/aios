package filesystem

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	directorylink "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills/directory-link"
	"golang.org/x/sys/windows"
)

func currentToken(t *testing.T) (windows.Token, *windows.SID) {
	t.Helper()
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE|windows.TOKEN_IMPERSONATE, &token); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := token.Close(); err != nil {
			t.Error(err)
		}
	})
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	return token, user.User.Sid
}

// 独立读取真实句柄的 SD；不使用产品的 verifyPrivate 作为成功 oracle。
func independentDescriptor(t *testing.T, file string, user *windows.SID, empty bool) {
	t.Helper()
	ptr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(ptr, windows.GENERIC_READ|windows.READ_CONTROL, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := windows.CloseHandle(handle); err != nil {
			t.Error(err)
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
	if control&windows.SE_DACL_PROTECTED == 0 || !owner.Equals(user) || acl == nil || acl.AceCount != 1 {
		t.Fatal("descriptor not protected current-user-only")
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(acl, 0, &ace); err != nil {
		t.Fatal(err)
	}
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags != 0 || uint32(ace.Mask) != 0x1f01ff || !(*windows.SID)(unsafe.Pointer(&ace.SidStart)).Equals(user) {
		t.Fatal("unexpected access rule")
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		t.Fatal(err)
	}
	if empty && (info.FileSizeHigh != 0 || info.FileSizeLow != 0) {
		t.Fatal("private bytes reached file before input was read")
	}
}

type observingInput struct {
	t        *testing.T
	file     string
	user     *windows.SID
	body     *bytes.Reader
	observed bool
}

func (r *observingInput) Read(p []byte) (int, error) {
	if !r.observed {
		independentDescriptor(r.t, r.file, r.user, true)
		r.observed = true
	}
	return r.body.Read(p)
}

func requireRestrictedDenial(t *testing.T, token windows.Token, file string, access uint32) {
	t.Helper()
	world, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		t.Fatal(err)
	}
	// The private ACL only grants the current user. A second access check
	// against the restricting SID must deny access even for this same user.
	restriction := windows.SIDAndAttributes{Sid: world}
	const disableMaxPrivilege = 1
	var restricted windows.Token
	result, _, err := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken").Call(uintptr(token), disableMaxPrivilege, 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&restriction)), uintptr(unsafe.Pointer(&restricted)))
	if result == 0 {
		t.Fatalf("CreateRestrictedToken: %v", err)
	}
	defer func() {
		if err := restricted.Close(); err != nil {
			t.Error(err)
		}
	}()
	ptr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	result, _, err = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateLoggedOnUser").Call(uintptr(restricted))
	if result == 0 {
		t.Fatalf("ImpersonateLoggedOnUser: %v", err)
	}
	handle, openErr := windows.CreateFile(ptr, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err := windows.RevertToSelf(); err != nil {
		panic("test impersonation could not revert")
	}
	if openErr == nil {
		_ = windows.CloseHandle(handle)
		t.Fatal("restricted token accessed private file")
	}
	if !errors.Is(openErr, windows.ERROR_ACCESS_DENIED) {
		t.Fatal("restricted token failure was not access denied")
	}
}

func TestProtectionBeforeBytesAndActualRestrictedDenial(t *testing.T) {
	token, user := currentToken(t)
	file := filepath.Join(t.TempDir(), "private")
	reader := &observingInput{t: t, file: file, user: user, body: bytes.NewReader([]byte("private\x00\xff"))}
	if _, err := WriteExclusive(file, reader); err != nil {
		t.Fatal(err)
	}
	if !reader.observed {
		t.Fatal("input observation never executed")
	}
	independentDescriptor(t, file, user, false)
	// 所有产品句柄已经关闭，拒绝不能由共享模式冲突冒充 ACL 拒绝。
	requireRestrictedDenial(t, token, file, windows.GENERIC_READ)
	requireRestrictedDenial(t, token, file, windows.GENERIC_WRITE)
	f, err := os.OpenFile(file, os.O_RDWR, 0)
	if err != nil {
		t.Fatal("current user cannot open private file read/write")
	}
	if _, err = f.WriteAt([]byte("P"), 0); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteExclusive(file, bytes.NewReader(nil)); !errors.Is(err, os.ErrExist) {
		t.Fatal("protected collision not refused")
	}
	independentDescriptor(t, file, user, false)
}

func TestReparseParentAndWindowsAliasesRefused(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real"), filepath.Join(dir, "linked")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := directorylink.Create(real, link); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{link, filepath.Join(link, "backup"), filepath.Join(dir, "CON"), filepath.Join(dir, "backup:stream"), filepath.Join(dir, "trailing.")} {
		if _, err := WriteExclusive(file, bytes.NewReader([]byte("never"))); err == nil {
			t.Fatal("unsafe Windows target accepted")
		}
	}
	entries, err := os.ReadDir(real)
	if err != nil || len(entries) != 0 {
		t.Fatal("reparse traversal touched target")
	}
}

func TestUnprotectedHandleCannotPassVerification(t *testing.T) {
	_, user := currentToken(t)
	file, err := os.Create(filepath.Join(t.TempDir(), "inherited"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := verifyPrivate(windows.Handle(file.Fd()), user); err == nil {
		t.Fatal("inherited descriptor accepted")
	}
	if err := verifyPrivate(windows.InvalidHandle, user); err == nil {
		t.Fatal("operational security query failure accepted")
	}
}

var _ io.Reader = (*observingInput)(nil)

func TestCollisionPreservesExternalDescriptor(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "external"), filepath.Join(dir, "link")
	if err := os.WriteFile(target, []byte("external bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(target, link); err != nil {
		t.Fatal(err)
	}
	descriptor := func() string {
		sd, err := windows.GetNamedSecurityInfo(target, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		return sd.String()
	}
	before := descriptor()
	for _, name := range []string{target, link} {
		if _, err := WriteExclusive(name, bytes.NewReader([]byte("secret input"))); err == nil {
			t.Fatal("occupied target accepted")
		}
		if descriptor() != before {
			t.Fatal("collision changed external descriptor")
		}
		got, err := os.ReadFile(target)
		if err != nil || string(got) != "external bytes" {
			t.Fatal("collision changed external bytes")
		}
	}
}

func TestZeroSuffixedDeviceParentsSecurity(t *testing.T) {
	token, user := currentToken(t)
	for _, name := range []string{"COM0", "LPT0"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), name)
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "backup")
			reader := &observingInput{t: t, file: file, user: user, body: bytes.NewReader([]byte("private bytes"))}
			if _, err := WriteExclusive(file, reader); err != nil {
				t.Fatal("legal parent could not create protected file")
			}
			if !reader.observed {
				t.Fatal("pre-input descriptor observation missing")
			}
			independentDescriptor(t, file, user, false)
			requireRestrictedDenial(t, token, file, windows.GENERIC_READ)
			requireRestrictedDenial(t, token, file, windows.GENERIC_WRITE)
		})
	}
}

func TestReservedDeviceFormsRefuseBeforeInput(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"CON", "NUL", "PRN", "AUX", "COM1", "COM9", "LPT1", "LPT9", "CON.txt", "COM1.log", "LPT9.json", "COM¹", "COM².txt", "LPT³.log", "trailing.", "trailing "} {
		read := false
		reader := inputFunc(func([]byte) (int, error) { read = true; return 0, io.EOF })
		if _, err := WriteExclusive(filepath.Join(dir, name), reader); err == nil || read {
			t.Fatal("reserved or ambiguous name accepted private input")
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatal("refused device path left a filesystem entry")
	}
}
