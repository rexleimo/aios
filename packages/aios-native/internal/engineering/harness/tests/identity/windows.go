//go:build windows

package identity

import (
	"errors"
	"golang.org/x/sys/windows"
	"strconv"
)

type Observation struct {
	Exists   bool
	Creation string
	State    string
}

func Probe(pid int) (Observation, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return Observation{}, nil
	}
	if err != nil {
		return Observation{}, err
	}
	defer windows.CloseHandle(h)
	var creation, exit, kernel, user windows.Filetime
	if err = windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return Observation{}, err
	}
	wait, err := windows.WaitForSingleObject(h, 0)
	if err != nil {
		return Observation{}, err
	}
	return Observation{Exists: wait != windows.WAIT_OBJECT_0, Creation: strconv.FormatUint(uint64(creation.HighDateTime)<<32|uint64(creation.LowDateTime), 10)}, nil
}
