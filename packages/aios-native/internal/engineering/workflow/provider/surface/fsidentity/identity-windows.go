//go:build windows

package fsidentity

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
)

func Read(path string) (map[string]string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(handle)
	var stat windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(handle, &stat); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	mode := uint32(0666)
	if stat.FileAttributes&windows.FILE_ATTRIBUTE_READONLY != 0 {
		mode = 0444
	}
	if info.Mode()&os.ModeSymlink != 0 {
		mode |= 0120000
	} else if info.IsDir() {
		mode |= 0040000 | 0111
	} else {
		mode |= 0100000
	}
	return map[string]string{"device": fmt.Sprint(stat.VolumeSerialNumber), "inode": fmt.Sprint(uint64(stat.FileIndexHigh)<<32 | uint64(stat.FileIndexLow)), "mode": fmt.Sprint(mode)}, nil
}
