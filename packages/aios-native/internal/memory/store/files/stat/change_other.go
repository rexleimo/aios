//go:build !windows && !linux && !darwin

package stat

import (
	"fmt"
	"os"
)

func changeTime(_ string, _ os.FileInfo) (int64, error) {
	return 0, fmt.Errorf("Memo file change-time signature unsupported on this platform")
}
