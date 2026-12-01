// Package credentials owns the existing browser credential keys and OS boundary.
package credentials

import (
	"context"
	"errors"
	"runtime"
)

const (
	Xiaohongshu = "xiaohongshu"
	Jimeng      = "jimeng"
	Password    = "password"
	Username    = "username"
)

var Sites = []string{Xiaohongshu, Jimeng}

var (
	ErrPlatform    = errors.New("macOS Keychain is unavailable on this platform.")
	ErrUnavailable = errors.New("macOS Keychain is unavailable.")
	ErrDenied      = errors.New("Credential access denied.")
	ErrFailed      = errors.New("Credential operation failed.")
	ErrTimeout     = errors.New("Credential operation timed out.")
	ErrData        = errors.New("Credential data is unavailable.")
)

type Key struct {
	Site    string
	Account string
	Kind    string
}

// Value distinguishes a missing entry from a present, empty entry.
type Value struct {
	Text    string
	Present bool
}

// Store never discovers a new credential authority. Read follows Python strip.
type Store interface {
	Exists(context.Context, Key) (bool, error)
	Read(context.Context, Key) (Value, error)
	Replace(context.Context, Key, string) error
	Delete(context.Context, Key) (bool, error)
}

func Supported(site string) bool { return site == Xiaohongshu || site == Jimeng }

// SystemStore selects real platform authority without reading any credentials.
// Constructor injection, not a production environment switch, supplies test stores.
func SystemStore() Store {
	if runtime.GOOS != "darwin" {
		return unavailable{}
	}
	return NewKeychain(CommandRunner{Executable: "/usr/bin/security"})
}

type unavailable struct{}

func (unavailable) Exists(context.Context, Key) (bool, error)  { return false, ErrPlatform }
func (unavailable) Read(context.Context, Key) (Value, error)   { return Value{}, ErrPlatform }
func (unavailable) Replace(context.Context, Key, string) error { return ErrPlatform }
func (unavailable) Delete(context.Context, Key) (bool, error)  { return false, ErrPlatform }

// Message is the only public rendering of credential failures. Never concatenate
// underlying process/OS errors: they may contain values, argv or private paths.
func Message(err error) string {
	for _, known := range []error{ErrPlatform, ErrUnavailable, ErrDenied, ErrTimeout, ErrData} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return ErrFailed.Error()
}
