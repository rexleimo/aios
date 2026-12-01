//go:build !windows

package cleanup_test

import (
	"os"
	"syscall"
)

func processEnded(pid int) bool {
	p, e := os.FindProcess(pid)
	if e != nil {
		return true
	}
	defer p.Release()
	return p.Signal(syscall.Signal(0)) != nil
}
func waitProcessEnded(pid int) bool { return processEnded(pid) }
