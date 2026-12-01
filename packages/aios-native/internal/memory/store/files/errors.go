package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

// SystemError keeps the OS cause while presenting the synchronous Node file
// operation's public error. Policy and API serialization stay with their owners.
type SystemError struct {
	Code, Syscall, Path, Dest string
	Errno                     int
	cause                     error
	description               string
}

func (e *SystemError) Error() string {
	message := fmt.Sprintf("%s: %s, %s", e.Code, e.description, e.Syscall)
	if e.Path != "" {
		message += " '" + e.Path + "'"
	}
	if e.Dest != "" {
		message += " -> '" + e.Dest + "'"
	}
	return message
}
func (e *SystemError) Unwrap() error { return e.cause }

func fileError(err error, file, operation string) error {
	if err == nil {
		return nil
	}
	code, description := "", ""
	// Node recursive mkdir reports EEXIST when its requested directory is a file.
	// Inspect the operation target; do not relabel unrelated ENOTDIR failures.
	if operation == "mkdir" {
		if info, statErr := os.Stat(file); statErr == nil && !info.IsDir() {
			err = &os.PathError{Op: "mkdir", Path: file, Err: syscall.EEXIST}
		}
	}
	switch {
	case errors.Is(err, syscall.EISDIR):
		code, description = "EISDIR", "illegal operation on a directory"
	case errors.Is(err, fs.ErrNotExist):
		code, description = "ENOENT", "no such file or directory"
	case errors.Is(err, syscall.ENOTDIR):
		code, description = "ENOTDIR", "not a directory"
	case errors.Is(err, fs.ErrPermission):
		code, description = "EACCES", "permission denied"
		if runtime.GOOS == "windows" {
			code, description = "EPERM", "operation not permitted"
		}
	case errors.Is(err, fs.ErrExist):
		code, description = "EEXIST", "file already exists"
	default:
		// Windows directory handles report ERROR_INVALID_FUNCTION for reads.
		if info, statErr := os.Stat(file); statErr == nil && info.IsDir() {
			code, description = "EISDIR", "illegal operation on a directory"
		} else {
			return err
		}
	}
	call, publicPath := "open", file
	if operation == "mkdir" || operation == "rename" {
		call = operation
	}
	if runtime.GOOS == "windows" {
		publicPath = filepath.Clean(file)
	}
	if code == "EISDIR" && (operation == "read" || operation == "append" && runtime.GOOS == "windows") {
		call, publicPath = "read", ""
		if operation == "append" {
			call = "write"
		}
	}
	errno := 0
	if runtime.GOOS == "windows" {
		errno = map[string]int{"EISDIR": -4068, "ENOENT": -4058, "ENOTDIR": -4052, "EACCES": -4092, "EPERM": -4048, "EEXIST": -4075}[code]
	} else {
		var number syscall.Errno
		if errors.As(err, &number) {
			errno = -int(number)
		}
	}
	return &SystemError{Code: code, Syscall: call, Path: publicPath, Errno: errno, cause: err, description: description}
}

func renameError(err error, source, destination string) error {
	projected := fileError(err, source, "rename")
	if system, ok := projected.(*SystemError); ok {
		system.Dest = destination
	}
	return projected
}
