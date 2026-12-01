package cleanup_test

import "golang.org/x/sys/windows"

func processEnded(pid int) bool {
	handle, e := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if e == windows.ERROR_INVALID_PARAMETER {
		return true
	}
	if e != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	status, e := windows.WaitForSingleObject(handle, 0)
	return e == nil && status == windows.WAIT_OBJECT_0
}
func waitProcessEnded(pid int) bool {
	handle, e := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if e == windows.ERROR_INVALID_PARAMETER {
		return true
	}
	if e != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	status, e := windows.WaitForSingleObject(handle, 5000)
	return e == nil && status == windows.WAIT_OBJECT_0
}
