package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type extractor struct {
	root  string
	seen  map[string]bool
	bytes int64
}

func (e *extractor) put(ctx context.Context, name string, mode os.FileMode, size int64, input io.Reader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.ContainsAny(name, "\\:\x00") || path.IsAbs(name) {
		return fmt.Errorf("invalid release member: %s", name)
	}
	parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
	if len(parts) == 0 || parts[0] != "aios" {
		return fmt.Errorf("release archive must contain aios root")
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("invalid release member: %s", name)
		}
	}
	if len(parts) == 1 {
		if mode.IsDir() {
			return nil
		}
		return fmt.Errorf("release root is not directory")
	}
	rel := strings.Join(parts[1:], "/")
	key := strings.ToLower(rel)
	if e.seen[key] {
		return fmt.Errorf("duplicate release member: %s", name)
	}
	e.seen[key] = true
	if mode&os.ModeSymlink != 0 || !mode.IsDir() && !mode.IsRegular() {
		return fmt.Errorf("unsupported release member: %s", name)
	}
	target := filepath.Join(e.root, filepath.FromSlash(rel))
	if mode.IsDir() {
		return os.MkdirAll(target, 0755)
	}
	if size < 0 || size > 1<<30 || e.bytes+size > 4<<30 {
		return fmt.Errorf("release archive expansion limit exceeded")
	}
	e.bytes += size
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	permissions := os.FileMode(0644)
	if mode.Perm()&0111 != 0 {
		permissions = 0755
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, permissions)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, io.LimitReader(input, size+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written != size {
		return fmt.Errorf("truncated release member: %s", name)
	}
	return nil
}
func extract(ctx context.Context, archive, root, format string) error {
	e := extractor{root: root, seen: map[string]bool{}}
	if format == "aios.zip" {
		reader, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer reader.Close()
		for _, file := range reader.File {
			input, err := file.Open()
			if err != nil {
				return err
			}
			err = e.put(ctx, file.Name, file.Mode(), int64(file.UncompressedSize64), input)
			closeErr := input.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
		}
		return nil
	}
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer compressed.Close()
	reader := tar.NewReader(compressed)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeDir {
			return fmt.Errorf("unsupported release tar member: %s", header.Name)
		}
		if err = e.put(ctx, header.Name, header.FileInfo().Mode(), header.Size, reader); err != nil {
			return err
		}
	}
	// Drain through gzip trailer to authenticate its CRC and uncompressed size.
	_, err = io.Copy(io.Discard, compressed)
	return err
}
