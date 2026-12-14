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
func (e *NativeExecutor) resolveWindows(command string) string {
	if command == "" {
		return ""
	}
	getEnv := func(key string) string {
		if e.Environment != nil {
			for k, v := range e.Environment {
				if strings.EqualFold(k, key) {
					return v
				}
			}
			return ""
		}
		return os.Getenv(key)
	}
	pathVal := getEnv("PATH")
	var pathext []string
	if raw := getEnv("PATHEXT"); raw != "" {
		for _, ext := range strings.Split(raw, ";") {
			ext = strings.ToLower(strings.TrimSpace(ext))
			if ext != "" {
				pathext = append(pathext, ext)
			}
		}
	}
	if len(pathext) == 0 {
		pathext = []string{".com", ".exe", ".bat", ".cmd", ".ps1"}
	}
	regularFile := func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	}
	tryExtensions := func(base string) string {
		if filepath.Ext(base) != "" {
			if regularFile(base) {
				return base
			}
			return ""
		}
		for _, ext := range pathext {
			candidate := base + ext
			if regularFile(candidate) {
				return candidate
			}
		}
		return ""
	}
	if filepath.IsAbs(command) || strings.ContainsAny(command, `/\`) {
		return tryExtensions(command)
	}
	for _, dir := range filepath.SplitList(pathVal) {
		if dir == "" {
			continue
		}
		if match := tryExtensions(filepath.Join(dir, command)); match != "" {
			return match
		}
	}
	return ""
}
func (e *NativeExecutor) Capture(ctx context.Context, command string, args []string, timeout time.Duration) (Capture, error) {
	var out, stderr bytes.Buffer
	program := command
	argv := args
	if runtime.GOOS == "windows" {
		resolved := e.resolveWindows(command)
		if resolved == "" {
			return Capture{Status: -1}, nil
		}
		ext := strings.ToLower(filepath.Ext(resolved))
		if ext == ".exe" || ext == ".com" {
			program = resolved
			argv = args
		} else {
			shell, flags, err := e.shell()
			if err != nil {
				return Capture{Status: -1}, err
			}
			words := []string{"&", psQuote(resolved)}
			for _, arg := range args {
				words = append(words, psQuote(arg))
			}
			program = shell
			argv = append(flags, strings.Join(words, " ")+"; if ($null -ne $LASTEXITCODE) { exit $LASTEXITCODE }; if (-not $?) { exit 1 }")
		}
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
