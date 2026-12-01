//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package probes

import "syscall"

func alive(pid float64) bool {
	if pid > float64(int(^uint(0)>>1)) {
		return true
	}
	// Signal zero queries existence; it sends no signal and grants no ownership.
	return syscall.Kill(int(pid), 0) != syscall.ESRCH
}
