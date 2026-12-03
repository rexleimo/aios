//go:build !windows && !linux && !darwin

package lease

import "fmt"

func Identity(pid int) (string, bool, error) {
	return "", false, fmt.Errorf("workflow process identity unavailable on this platform")
}
