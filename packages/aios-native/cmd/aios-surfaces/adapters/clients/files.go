package clients

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	app "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/clients"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func object(fields ...v.Member) *v.Value        { return v.NewObject(fields...) }
func field(key string, value *v.Value) v.Member { return v.Field(key, value) }
func str(value string) *v.Value                 { return v.NewString(value) }
func get(value *v.Value, key string) string {
	item := value.Get(key)
	if item == nil || item.Kind == v.Null {
		return ""
	}
	return item.CoerceString()
}
func null() *v.Value { return &v.Value{Kind: v.Null} }

func InspectExecutable(candidate string) (*v.Value, error) {
	if !filepath.IsAbs(candidate) {
		return nil, &app.Error{Code: "INVALID_EXECUTABLE", Message: "Executable resolver must return an absolute path."}
	}
	executable := filepath.Clean(candidate)
	current := executable
	links := v.NewArray()
	for depth := 0; depth <= 12; depth++ {
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		identity, err := fileIdentity(current, info)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			if !info.Mode().IsRegular() {
				return nil, &app.Error{Code: "INVALID_EXECUTABLE", Message: "Resolved executable is not a regular file."}
			}
			if err := executableAccess(current, info); err != nil {
				return nil, err
			}
			real, err := filepath.EvalSymlinks(executable)
			if err != nil {
				return nil, err
			}
			if real != current {
				return nil, &app.Error{Code: "EXECUTABLE_CHANGED", Message: "Executable changed while resolving symlinks."}
			}
			return object(field("path", str(executable)), field("realPath", str(real)), field("identity", identity), field("links", links)), nil
		}
		if depth == 12 {
			return nil, &app.Error{Code: "INVALID_EXECUTABLE", Message: "Executable symlink chain exceeds the safety limit."}
		}
		target, err := os.Readlink(current)
		if err != nil {
			return nil, err
		}
		links.Items = append(links.Items, object(field("path", str(current)), field("target", str(target)), field("identity", identity)))
		if filepath.IsAbs(target) {
			current = filepath.Clean(target)
		} else {
			current = filepath.Join(filepath.Dir(current), target)
		}
	}
	return nil, fmt.Errorf("executable resolution incomplete")
}
func (n *Native) resolve(name string) (*v.Value, error) {
	suffixes := []string{""}
	if n.Platform == "win32" {
		suffixes = []string{".exe", ".cmd", ".bat", ""}
	}
	for _, directory := range filepath.SplitList(get(n.Environment, "PATH")) {
		if !filepath.IsAbs(directory) {
			continue
		}
		for _, suffix := range suffixes {
			candidate := filepath.Join(directory, name+suffix)
			executable, err := InspectExecutable(candidate)
			if err == nil {
				return executable, nil
			}
			if os.IsNotExist(err) || os.IsPermission(err) || strings.Contains(err.Error(), "not a directory") {
				continue
			}
			return nil, err
		}
	}
	return nil, nil
}
func readMetadata(file string) (*v.Value, *v.Value, error) {
	handle, err := os.Open(file)
	if err != nil {
		return nil, nil, err
	}
	defer handle.Close()
	before, err := handle.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !before.Mode().IsRegular() || before.Size() > 65536 {
		return nil, nil, fmt.Errorf("metadata size/type")
	}
	identity, err := fileIdentity(file, before)
	if err != nil {
		return nil, nil, err
	}
	bytes, err := io.ReadAll(io.LimitReader(handle, 65537))
	if err != nil {
		return nil, nil, err
	}
	after, err := handle.Stat()
	if err != nil {
		return nil, nil, err
	}
	readback, err := fileIdentity(file, after)
	if err != nil {
		return nil, nil, err
	}
	if len(bytes) > 65536 || app.Hash(identity) != app.Hash(readback) {
		return nil, nil, fmt.Errorf("metadata changed")
	}
	data, err := v.Parse(bytes)
	if err != nil {
		return nil, nil, err
	}
	digest := sha256.Sum256(bytes)
	evidence := object(field("type", str("package-metadata")), field("path", str(file)), field("digest", str(hex.EncodeToString(digest[:]))), field("identity", readback))
	return data, evidence, nil
}

type DirectoryLock struct{ Path string }

func (l DirectoryLock) Acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Mkdir(l.Path, 0700)
}
func (l DirectoryLock) Release(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Remove(l.Path)
}

// libuv/Node forms milliseconds from seconds plus fractional nanoseconds.
// Converting the full nanosecond epoch to float first loses revision precision.
func milliseconds(nanoseconds int64) string {
	return strconv.FormatFloat(float64(nanoseconds/1e9)*1e3+float64(nanoseconds%1e9)/1e6, 'f', -1, 64)
}
