package supervisor_test

import (
	"fmt"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

type identity struct {
	handle   windows.Handle
	creation windows.Filetime
}

func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}
func retain(pid int) (*identity, error) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return nil, err
	}
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &identity{h, creation}, nil
}
func (i *identity) Close() error { return windows.CloseHandle(i.handle) }
func (i *identity) Ended() (bool, error) {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(i.handle, &creation, &exit, &kernel, &user); err != nil {
		return false, err
	}
	if creation != i.creation {
		return false, fmt.Errorf("retained creation identity changed")
	}
	state, err := windows.WaitForSingleObject(i.handle, 0)
	return state == windows.WAIT_OBJECT_0, err
}
