package credentials

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

// CommandRunner uses the existing child-tree owner. Prefix/Env are explicit Go
// constructor dependencies for an owned fixture executable, never env switches
// read by the production store. Returned errors contain no captured OS payload.
type CommandRunner struct {
	Executable string
	Prefix     []string
	Env        []string
}

func (r CommandRunner) Run(ctx context.Context, args []string) (Result, error) {
	if filepath.IsAbs(r.Executable) {
		if _, err := os.Stat(r.Executable); errors.Is(err, os.ErrNotExist) {
			return Result{}, ErrUnavailable
		}
	}
	var stdout, stderr bytes.Buffer
	argv := append(append([]string{}, r.Prefix...), args...)
	cmd, cleanup, err := process.Start(ctx, process.Spec{Path: r.Executable, Args: argv, Env: r.Env}, &stdout, &stderr)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
			return Result{}, ErrUnavailable
		}
		return Result{}, ErrFailed
	}
	defer cleanup()
	err = cmd.Wait()
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	status := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return Result{}, ErrFailed
		}
		status = exit.ExitCode()
	}
	return Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes(), ExitCode: status}, nil
}
