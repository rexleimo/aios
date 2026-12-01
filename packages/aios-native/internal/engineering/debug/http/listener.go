package http

import (
	"errors"
	"runtime"
	"syscall"
)

func AddressInUse(err error) bool {
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	// Windows bind reports Winsock WSAEADDRINUSE, not the POSIX errno alias.
	return runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10048))
}
