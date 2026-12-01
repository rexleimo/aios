package filesystem

import (
	"errors"
	"io"
	"os"
)

// Move preserves the oracle's rename-first, copy/unlink-on-cross-device contract.
// Copy and close errors retain the source rather than claiming successful archive.
func Move(source, target string) error {
	if err := os.Rename(source, target); err == nil {
		return nil
	} else if !crossDevice(err) {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		return errors.Join(err, in.Close())
	}
	_, copyErr := io.Copy(out, in)
	if err = errors.Join(copyErr, out.Close(), in.Close()); err != nil {
		return err
	}
	return os.Remove(source)
}
