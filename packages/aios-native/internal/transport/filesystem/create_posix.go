//go:build !windows

package filesystem

import "os"

func createPrivate(name string) (*os.File, func() error, error) {
	file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	return file, func() error { return nil }, err
}

func verifyPathIdentity(file *os.File) error {
	held, err := file.Stat()
	if err != nil {
		return err
	}
	named, err := os.Lstat(file.Name())
	if err != nil {
		return err
	}
	if !named.Mode().IsRegular() || !os.SameFile(held, named) {
		return os.ErrPermission
	}
	return nil
}
