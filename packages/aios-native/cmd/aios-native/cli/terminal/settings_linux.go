package terminal

import "golang.org/x/sys/unix"

func readSettings(fd int) (*unix.Termios, error) {
	return unix.IoctlGetTermios(fd, unix.TCGETS)
}
