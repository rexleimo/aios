//go:build !windows

package directorylink

import "os"

func Create(source, target string) error { return os.Symlink(source, target) }
