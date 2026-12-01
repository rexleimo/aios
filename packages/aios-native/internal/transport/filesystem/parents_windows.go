package filesystem

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// 保留不共享写入/删除的目录句柄，防止检查后父目录被替换或改为 reparse。
func pinParents(name string) (func() error, error) {
	var handles []windows.Handle
	release := func() error {
		var err error
		for i := len(handles) - 1; i >= 0; i-- {
			err = errors.Join(err, windows.CloseHandle(handles[i]))
		}
		handles = nil
		return err
	}
	fail := func(err error) (func() error, error) { return nil, errors.Join(err, release()) }
	name = strings.ReplaceAll(name, "/", `\`)
	volume := filepath.VolumeName(name)
	// 此接口仅支持普通本地绝对路径；拒绝设备命名空间、UNC、ADS 和规范化别名。
	if len(volume) != 2 || volume[1] != ':' || !filepath.IsAbs(name) {
		return fail(os.ErrInvalid)
	}
	parts := strings.Split(strings.TrimPrefix(name[len(volume):], `\`), `\`)
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, ":\x00") || strings.TrimRight(part, " .") != part {
			return fail(os.ErrInvalid)
		}
		base := strings.ToUpper(strings.TrimRight(strings.SplitN(part, ".", 2)[0], " "))
		// Win32 保留端口1..9及上标¹²³；COM0/LPT0是普通合法文件名。
		port := len([]rune(base)) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && strings.ContainsAny(base[3:], "123456789¹²³")
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || port {
			return fail(os.ErrInvalid)
		}
	}
	current := volume + `\`
	for i := 0; i < len(parts); i++ {
		if i > 0 {
			current = filepath.Join(current, parts[i-1])
		}
		ptr, err := windows.UTF16PtrFromString(current)
		if err != nil {
			return fail(err)
		}
		handle, err := windows.CreateFile(ptr, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING,
			windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			return fail(err)
		}
		handles = append(handles, handle)
		var info windows.ByHandleFileInformation
		if err = windows.GetFileInformationByHandle(handle, &info); err != nil {
			return fail(err)
		}
		if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
			return fail(os.ErrPermission)
		}
	}
	return release, nil
}
