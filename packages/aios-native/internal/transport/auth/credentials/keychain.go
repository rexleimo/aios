package credentials

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

type Runner interface {
	Run(context.Context, []string) (Result, error)
}

type Keychain struct{ runner Runner }

// NewKeychain is the narrow, explicit adapter seam used by constructor fixtures.
// Production platform selection belongs only to SystemStore.
func NewKeychain(runner Runner) *Keychain { return &Keychain{runner: runner} }

func service(key Key) (string, error) {
	if !Supported(key.Site) || key.Kind != Password && key.Kind != Username {
		return "", ErrFailed
	}
	name := "aios-browser-mcp/" + key.Site
	if key.Kind == Username {
		name += "/username"
	}
	return name, nil
}

func (k *Keychain) invoke(parent context.Context, args []string) (Result, bool, error) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	if k.runner == nil {
		return Result{}, false, ErrUnavailable
	}
	result, err := k.runner.Run(ctx, args)
	defer clear(result.Stderr)
	if parent.Err() != nil {
		return Result{}, false, parent.Err()
	}
	if ctx.Err() != nil {
		return Result{}, false, ErrTimeout
	}
	if err != nil {
		return Result{}, false, err
	}
	if result.ExitCode == 0 {
		return result, true, nil
	}
	message := strings.ToLower(string(result.Stderr))
	if result.ExitCode == 44 || strings.Contains(message, "could not be found") {
		return Result{}, false, nil
	}
	if strings.Contains(message, "denied") || strings.Contains(message, "interaction is not allowed") {
		return Result{}, false, ErrDenied
	}
	return Result{}, false, ErrFailed
}

func (k *Keychain) find(ctx context.Context, key Key, read bool) (Value, error) {
	name, err := service(key)
	if err != nil {
		return Value{}, err
	}
	args := []string{"find-generic-password", "-s", name, "-a", key.Account}
	if read {
		args = append(args, "-w")
	}
	result, found, err := k.invoke(ctx, args)
	defer clear(result.Stdout)
	if err != nil || !found {
		return Value{}, err
	}
	if !read {
		return Value{Present: true}, nil
	}
	if !utf8.Valid(result.Stdout) {
		return Value{}, ErrData
	}
	return Value{Text: Strip(string(result.Stdout)), Present: true}, nil
}

func (k *Keychain) Exists(ctx context.Context, key Key) (bool, error) {
	value, err := k.find(ctx, key, false)
	return value.Present, err
}

func (k *Keychain) Read(ctx context.Context, key Key) (Value, error) { return k.find(ctx, key, true) }

func (k *Keychain) Delete(ctx context.Context, key Key) (bool, error) {
	name, err := service(key)
	if err != nil {
		return false, err
	}
	result, found, err := k.invoke(ctx, []string{"delete-generic-password", "-s", name, "-a", key.Account})
	clear(result.Stdout)
	return found, err
}

func (k *Keychain) Replace(ctx context.Context, key Key, text string) error {
	if _, err := k.Delete(ctx, key); err != nil {
		return err
	}
	name, err := service(key)
	if err != nil {
		return err
	}
	result, found, err := k.invoke(ctx, []string{"add-generic-password", "-s", name, "-a", key.Account, "-w", text, "-U"})
	clear(result.Stdout)
	if err == nil && !found {
		return ErrFailed
	}
	return err
}
