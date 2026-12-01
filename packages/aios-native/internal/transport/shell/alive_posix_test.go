//go:build !windows

package shell

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

func alive(pid int) bool {
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status"); err == nil && strings.Contains(string(b), "State:\tZ") {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}
