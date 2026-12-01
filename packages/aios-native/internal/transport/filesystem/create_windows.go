package filesystem

import (
	"errors"
	"os"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

func verifyPrivate(handle windows.Handle, user *windows.SID) error {
	sd, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	control, _, err := sd.Control()
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if control&windows.SE_DACL_PROTECTED == 0 || owner == nil || !owner.Equals(user) || acl == nil || acl.AceCount != 1 {
		return os.ErrPermission
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(acl, 0, &ace); err != nil {
		return err
	}
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags != 0 || uint32(ace.Mask) != 0x1f01ff || !(*windows.SID)(unsafe.Pointer(&ace.SidStart)).Equals(user) {
		return os.ErrPermission
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 || info.FileSizeHigh != 0 || info.FileSizeLow != 0 || info.NumberOfLinks != 1 {
		return os.ErrPermission
	}
	return nil
}

func createPrivate(name string) (*os.File, func() error, error) {
	if !utf8.ValidString(name) {
		return nil, nil, os.ErrInvalid
	}
	release, err := pinParents(name)
	if err != nil {
		return nil, nil, err
	}
	fail := func(err error) (*os.File, func() error, error) { return nil, nil, errors.Join(err, release()) }
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		return fail(err)
	}
	user, userErr := token.GetTokenUser()
	if err := errors.Join(userErr, token.Close()); err != nil {
		return fail(err)
	}
	sid := user.User.Sid
	sd, err := windows.SecurityDescriptorFromString("O:" + sid.String() + "D:P(A;;FA;;;" + sid.String() + ")")
	if err != nil {
		return fail(err)
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return fail(err)
	}
	handle, err := windows.CreateFile(ptr, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.READ_CONTROL, windows.FILE_SHARE_READ,
		&sa, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return fail(err)
	}
	if err := verifyPrivate(handle, sid); err != nil {
		return fail(errors.Join(err, windows.CloseHandle(handle)))
	}
	return os.NewFile(uintptr(handle), name), release, nil
}

// 发布前在原始句柄仍持有且禁止共享删除时确认路径身份，查询失败不得成功。
func verifyPathIdentity(file *os.File) error {
	var original, named windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &original); err != nil {
		return err
	}
	ptr, err := windows.UTF16PtrFromString(file.Name())
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(ptr, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	queryErr := windows.GetFileInformationByHandle(handle, &named)
	if err := errors.Join(queryErr, windows.CloseHandle(handle)); err != nil {
		return err
	}
	if named.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 || named.NumberOfLinks != 1 ||
		named.VolumeSerialNumber != original.VolumeSerialNumber || named.FileIndexHigh != original.FileIndexHigh || named.FileIndexLow != original.FileIndexLow {
		return os.ErrPermission
	}
	return nil
}
