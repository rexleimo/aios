//go:build !windows && !linux

package lease

import (
	"fmt"
	"os"
)

func openGuard(path string) (*os.File, error) {
	return nil, fmt.Errorf("workflow guard unavailable on this platform")
}
func tryLock(file *os.File) (bool, error) {
	return false, fmt.Errorf("workflow guard unavailable on this platform")
}
func unlock(file *os.File) error { return nil }
func ParentIdentity(path string) (string, error) {
	return "", fmt.Errorf("workflow guard unavailable on this platform")
}
