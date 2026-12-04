package stat

import (
	"os"
	"syscall"
)

func changeTime(_ string, info os.FileInfo) (int64, error) {
	return info.Sys().(*syscall.Stat_t).Ctimespec.Nano(), nil
}
