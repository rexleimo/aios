package stat

import (
	"os"
	"syscall"
)

func changeTime(_ string, info os.FileInfo) (int64, error) {
	value := info.Sys().(*syscall.Stat_t)
	return value.Ctim.Sec*1e9 + value.Ctim.Nsec, nil
}
