//go:build windows

package clients

import (
	"fmt"
	"os"
	"unsafe"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/sys/windows"
)

func executableAccess(_ string, _ os.FileInfo) error { return nil }
func userID() string                                 { return "user" }
func fileIdentity(file string, info os.FileInfo) (*v.Value, error) {
	name, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(handle)
	var facts windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &facts); err != nil {
		return nil, err
	}
	var basic struct {
		CreationTime, LastAccessTime, LastWriteTime, ChangeTime int64
		Attributes                                              uint32
		Padding                                                 uint32
	}
	if err := windows.GetFileInformationByHandleEx(handle, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err != nil {
		return nil, err
	}
	mode := uint32(0100666)
	if facts.FileAttributes&windows.FILE_ATTRIBUTE_READONLY != 0 {
		mode = 0100444
	}
	if info.IsDir() {
		mode = 0040777
	}
	if info.Mode()&os.ModeSymlink != 0 {
		mode = 0120666
	}
	ino := uint64(facts.FileIndexHigh)<<32 | uint64(facts.FileIndexLow)
	// The original fs.stat uses Number fields, not bigint:true. Its source
	// revision string therefore includes IEEE754 rounding above 2^53.
	return object(field("dev", str(text16.FiniteNumberString(float64(facts.VolumeSerialNumber)))), field("ino", str(text16.FiniteNumberString(float64(ino)))), field("size", str(text16.FiniteNumberString(float64(info.Size())))), field("mode", str(fmt.Sprint(mode))), field("mtimeMs", str(milliseconds((basic.LastWriteTime-116444736000000000)*100))), field("ctimeMs", str(milliseconds((basic.ChangeTime-116444736000000000)*100)))), nil
}
