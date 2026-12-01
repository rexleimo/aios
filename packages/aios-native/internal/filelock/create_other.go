//go:build !windows

// Package filelock preserves native exclusive-create outcomes for file locks.
package filelock

import (
	"errors"
	"os"
)

func Create(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
}

func Busy(err error) bool { return errors.Is(err, os.ErrExist) }
