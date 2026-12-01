package readers

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func changeTime(file *os.File, info os.FileInfo) int64 {
	var basic struct {
		CreationTime, LastAccessTime, LastWriteTime, ChangeTime int64
		Attributes, Padding                                     uint32
	}
	if err := windows.GetFileInformationByHandleEx(windows.Handle(file.Fd()), windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err == nil {
		return basic.ChangeTime
	}
	return info.ModTime().UnixNano()
}
