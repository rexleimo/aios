package compression

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type NativeExecutor struct {
	Environment map[string]string
	Workspace   string
	Output      io.Writer
}

func psQuote(value string) string    { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }
func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }
func (e *NativeExecutor) environment() []string {
	if e.Environment == nil {
		return os.Environ()
	}
	result := []string{}
	for key, value := range e.Environment {
		result = append(result, key+"="+value)
	}
	return result
}
func (e *NativeExecutor) shell() (string, []string, error) {
	if runtime.GOOS == "windows" {
		root := e.Environment["SystemRoot"]
		if root == "" {
			root = os.Getenv("SystemRoot")
		}
		if root == "" {
			return "", nil, fmt.Errorf("Windows system root unavailable")
		}
		return filepath.Join(root, "System32/WindowsPowerShell/v1.0/powershell.exe"), []string{"-NoProfile", "-NonInteractive", "-Command"}, nil
	}
	return "/bin/bash", []string{"-c"}, nil
}
func (e *NativeExecutor) execute(parent context.Context, program string, args []string, timeout time.Duration, out, stderr io.Writer) (Capture, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	child, err := native.StartOwned(ctx, native.Spec{Path: program, Args: args, Cwd: e.Workspace, Env: e.environment()}, nil, out, stderr)
	if err != nil {
		if ctx.Err() != nil {
			if parent.Err() != nil {
				return Capture{Status: -1}, parent.Err()
			}
			return Capture{Status: -1, TimedOut: errors.Is(ctx.Err(), context.DeadlineExceeded)}, nil
		}
		return Capture{Status: -1}, nil
	}
	result, waitErr := child.Wait()
	closeErr := child.Close()
	if parent.Err() != nil {
		return Capture{Status: -1, Started: true}, parent.Err()
	}
	var exit *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exit) && ctx.Err() == nil || closeErr != nil && closeErr != waitErr || !result.InputJoined || !result.ReadersJoined || !result.OwnedTreeGone || result.CleanupError != nil {
		return Capture{}, fmt.Errorf("compression child failed lifetime ownership checks")
	}
	if ctx.Err() != nil {
		return Capture{Status: -1, Started: true, TimedOut: errors.Is(ctx.Err(), context.DeadlineExceeded)}, nil
	}
	return Capture{Status: result.ChildExit, Started: true}, nil
}
func (e *NativeExecutor) Capture(ctx context.Context, command string, args []string, timeout time.Duration) (Capture, error) {
	var out, stderr bytes.Buffer
	program := command
	argv := args
	if runtime.GOOS == "windows" {
		shell, flags, err := e.shell()
		if err != nil {
			return Capture{Status: -1}, err
		}
		words := []string{"&", psQuote(command)}
		for _, arg := range args {
			words = append(words, psQuote(arg))
		}
		program = shell
		argv = append(flags, strings.Join(words, " ")+"; if ($null -ne $LASTEXITCODE) { exit $LASTEXITCODE }; if (-not $?) { exit 1 }")
	} else if !filepath.IsAbs(program) {
		// Tools use this invocation's PATH, including a just-installed ~/.local/bin.
		program = ""
		for _, dir := range filepath.SplitList(e.Environment["PATH"]) {
			file := filepath.Join(dir, command)
			if info, err := os.Stat(file); err == nil && !info.IsDir() && info.Mode().Perm()&0111 != 0 {
				program = file
				break
			}
		}
		if program == "" && e.Environment == nil {
			program, _ = exec.LookPath(command)
		}
		if program == "" {
			return Capture{Status: -1}, nil
		}
	}
	result, err := e.execute(ctx, program, argv, timeout, &out, &stderr)
	result.Stdout = out.String()
	result.Stderr = stderr.String()
	return result, err
}
func (e *NativeExecutor) Script(ctx context.Context, script string, timeout time.Duration) (bool, error) {
	shell, flags, err := e.shell()
	if err != nil {
		return false, err
	}
	result, err := e.execute(ctx, shell, append(flags, script), timeout, e.Output, e.Output)
	return err == nil && result.Status == 0, err
}
