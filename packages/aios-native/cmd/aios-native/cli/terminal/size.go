//go:build !windows

// Package terminal reads terminal settings without changing borrowed descriptors.
package terminal

import (
	"errors"

	"golang.org/x/sys/unix"
)

// ReadSize bounds only timed noncanonical reads whose minimum exceeds one byte.
// A read for one byte cannot wait for a second byte after poll reports input.
// Zero-time and canonical terminals retain their ordinary bulk-read behavior.
func ReadSize(fd, capacity int) (int, error) {
	if capacity < 0 {
		return 0, unix.EINVAL
	}
	if capacity == 0 {
		return 0, nil
	}
	settings, err := readSettings(fd)
	if errors.Is(err, unix.ENOTTY) {
		return capacity, nil
	}
	if err != nil {
		return 0, err
	}
	if settings.Lflag&unix.ICANON == 0 && settings.Cc[unix.VMIN] > 1 && settings.Cc[unix.VTIME] > 0 {
		return 1, nil
	}
	return capacity, nil
}
