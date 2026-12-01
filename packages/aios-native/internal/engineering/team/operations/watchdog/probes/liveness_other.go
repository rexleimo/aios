//go:build !windows && !aix && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris

package probes

// Unsupported observation cannot establish death.
func alive(float64) bool { return true }
