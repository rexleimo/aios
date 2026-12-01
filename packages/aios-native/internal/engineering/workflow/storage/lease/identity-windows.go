//go:build windows

package lease

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
)

func Identity(pid int) (string, bool, error) {
	h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if e != nil {
		if errors.Is(e, windows.ERROR_INVALID_PARAMETER) {
			return "", false, nil
		}
		return "", false, e
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if e = windows.GetProcessTimes(h, &created, &exited, &kernel, &user); e != nil {
		return "", false, e
	}
	var code uint32
	if e = windows.GetExitCodeProcess(h, &code); e != nil {
		return "", false, e
	}
	return fmt.Sprintf("%d:%d", created.HighDateTime, created.LowDateTime), code == 259, nil
}
