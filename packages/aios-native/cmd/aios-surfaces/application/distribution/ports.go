// Package distribution owns staged replacement and recovery eligibility.
package distribution

import "context"

type File struct {
	Path      string
	Directory bool
	SHA256    string
	Bytes     int64
}
type Files interface {
	Inventory(context.Context, string) ([]File, error)
	Copy(context.Context, string, string) error
	Rename(context.Context, string, string) error
	Remove(context.Context, string) error
}
type Release struct {
	Tag        string `json:"tag"`
	Version    string `json:"version"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
}
type Releases interface {
	List(context.Context, string) ([]Release, error)
}
type Artifact interface {
	Authenticate(context.Context, string) (Runtime, error)
}
type Runtime struct {
	Executable string
	SHA256     string
	Root       string
}
