//go:build windows

// Package directorylink creates the directory link used by skill installation.
package directorylink

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Create uses a mount-point reparse record, matching Node's Windows 'junction'.
// Junction creation needs no symbolic-link privilege and never starts a shell.
func Create(source, target string) (err error) {
	absolute, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	substitute := `\??\` + absolute
	if strings.HasPrefix(absolute, `\\?\`) {
		substitute = `\??\` + strings.TrimPrefix(absolute, `\\?\`)
	} else if strings.HasPrefix(absolute, `\\`) {
		substitute = `\??\UNC\` + strings.TrimPrefix(absolute, `\\`)
	}
	sub, err := windows.UTF16FromString(substitute)
	if err != nil {
		return err
	}
	print, err := windows.UTF16FromString(absolute)
	if err != nil {
		return err
	}
	length := 16 + 2*(len(sub)+len(print))
	if length > 16384 {
		return fmt.Errorf("junction reparse record exceeds Windows limit")
	}
	record := make([]byte, length)
	binary.LittleEndian.PutUint32(record, windows.IO_REPARSE_TAG_MOUNT_POINT)
	binary.LittleEndian.PutUint16(record[4:], uint16(length-8))
	binary.LittleEndian.PutUint16(record[10:], uint16((len(sub)-1)*2))
	binary.LittleEndian.PutUint16(record[12:], uint16(len(sub)*2))
	binary.LittleEndian.PutUint16(record[14:], uint16((len(print)-1)*2))
	for index, unit := range append(sub, print...) {
		binary.LittleEndian.PutUint16(record[16+index*2:], unit)
	}
	if err = os.Mkdir(target, 0755); err != nil {
		return err
	}
	installed := false
	defer func() {
		if !installed {
			_ = os.Remove(target)
		}
	}()
	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return &os.PathError{Op: "junction", Path: target, Err: err}
	}
	defer func() {
		closeErr := windows.CloseHandle(handle)
		if err == nil && closeErr != nil {
			err = &os.PathError{Op: "close", Path: target, Err: closeErr}
		}
	}()
	var returned uint32
	if err = windows.DeviceIoControl(handle, windows.FSCTL_SET_REPARSE_POINT, &record[0], uint32(len(record)), nil, 0, &returned, nil); err != nil {
		return &os.PathError{Op: "junction", Path: target, Err: err}
	}
	installed = true
	return nil
}
