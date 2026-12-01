//go:build !windows

package maintenance

import "syscall"

func processIsAlive(pid float64) bool {
	if !eligiblePID(pid) || pid > 2147483647 {
		return false
	}
	err := syscall.Kill(int(pid), 0)
	return err == nil || err == syscall.EPERM
}
