//go:build linux

package lease

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

func Identity(pid int) (string, bool, error) {
	raw, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if errors.Is(e, os.ErrNotExist) {
		return "", false, nil
	}
	if e != nil {
		return "", false, e
	}
	fields := strings.Fields(string(raw[strings.LastIndexByte(string(raw), ')')+1:]))
	if len(fields) < 20 {
		return "", false, fmt.Errorf("invalid process identity")
	}
	boot, e := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if e != nil {
		return "", false, e
	}
	return strings.TrimSpace(string(boot)) + ":" + fields[19], fields[0] != "Z", nil
}
