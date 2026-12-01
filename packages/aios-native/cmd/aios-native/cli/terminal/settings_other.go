//go:build !windows && !linux && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd

package terminal

import "golang.org/x/sys/unix"

// Unknown terminal query protocols fail explicitly rather than risking a
// blocking read based on guessed ioctl numbers. No borrowed state is changed.
func readSettings(fd int) (*unix.Termios, error) {
	return nil, unix.ENOTSUP
}
