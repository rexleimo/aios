//go:build linux || darwin

package fsidentity

import (
	"fmt"
	"os"
	"syscall"
)

func Read(path string) (map[string]string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	stat := info.Sys().(*syscall.Stat_t)
	return map[string]string{"device": fmt.Sprint(stat.Dev), "inode": fmt.Sprint(stat.Ino), "mode": fmt.Sprint(stat.Mode)}, nil
}
