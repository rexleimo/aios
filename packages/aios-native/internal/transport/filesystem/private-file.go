// Package filesystem owns exclusive creation of private files before input is read.
package filesystem

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

type Result struct {
	SchemaVersion int   `json:"schemaVersion"`
	Private       bool  `json:"private"`
	Bytes         int64 `json:"bytes"`
}

// WriteExclusive never removes a pathname on failure: another object may now own
// that name. A protected incomplete file can remain, but cannot become success.
func WriteExclusive(name string, input io.Reader) (result Result, err error) {
	if !filepath.IsAbs(name) || input == nil {
		return result, os.ErrInvalid
	}
	file, release, err := createPrivate(name)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, file.Close(), release()) }()
	n, err := io.Copy(file, input)
	if err != nil {
		return result, err
	}
	if err = file.Sync(); err != nil {
		return result, err
	}
	if err = verifyPathIdentity(file); err != nil {
		return result, err
	}
	return Result{SchemaVersion: 1, Private: true, Bytes: n}, nil
}
