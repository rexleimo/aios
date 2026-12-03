//go:build darwin

package identity

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

type Observation struct {
	Exists   bool
	Creation string
	State    string
}

func Probe(pid int) (Observation, error) {
	rows, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
	if errors.Is(err, unix.ESRCH) || err == nil && len(rows) == 0 {
		return Observation{}, nil
	}
	if err != nil {
		return Observation{}, err
	}
	proc := rows[0].Proc
	const zombie = 5
	return Observation{proc.P_stat != zombie, fmt.Sprint(proc.P_starttime), fmt.Sprint(proc.P_stat)}, nil
}
