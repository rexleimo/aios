package storage

import (
	"os"
	"runtime"
)

// Directory durability is deliberately separate from successful file sync and
// process-crash readback. Windows does not expose a portable directory fsync.
func syncDirectory(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
func Durability() string {
	if runtime.GOOS == "windows" {
		return "file-sync-and-readback;directory-sync-unavailable"
	}
	return "file-and-directory-sync-with-readback"
}
