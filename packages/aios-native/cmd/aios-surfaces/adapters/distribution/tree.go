package distribution

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

type Store struct{}

func (Store) Inventory(ctx context.Context, root string) ([]d.File, error) {
	result := []d.File{}
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			if file == root && os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("preservation symlink requires explicit owner: %s", file)
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		row := d.File{Path: filepath.ToSlash(rel), Directory: entry.IsDir()}
		if !entry.IsDir() {
			if !entry.Type().IsRegular() {
				return fmt.Errorf("unsupported preservation type: %s", file)
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			hash := sha256.Sum256(raw)
			row.SHA256 = hex.EncodeToString(hash[:])
			row.Bytes = int64(len(raw))
		}
		result = append(result, row)
		return nil
	})
	return result, err
}
func (Store) Copy(ctx context.Context, source, destination string) error {
	return filepath.WalkDir(source, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("copy symlink requires explicit owner")
		}
		rel, err := filepath.Rel(source, file)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("copy unsupported file type")
		}
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		input, err := os.Open(file)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
		if err != nil {
			return err
		}
		_, err = io.Copy(output, input)
		closeErr := output.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
}
func (Store) Rename(ctx context.Context, a, b string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(a, b)
}
func (Store) Remove(ctx context.Context, file string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.RemoveAll(file)
}
