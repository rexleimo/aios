//go:build darwin

package lease

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

func Identity(pid int) (string, bool, error) {
	if pid <= 0 {
		return "", false, nil
	}
	rows, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
	if errors.Is(err, unix.ESRCH) || err == nil && len(rows) == 0 {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	proc := rows[0].Proc
	if len(rows) != 1 || int(proc.P_pid) != pid || proc.P_starttime.Sec <= 0 {
		return "", false, errors.New("invalid process identity")
	}
	const zombie = 5 // SZOMB in Darwin's sys/proc.h
	return fmt.Sprintf("%d:%06d", proc.P_starttime.Sec, proc.P_starttime.Usec), proc.P_stat != zombie, nil
}
