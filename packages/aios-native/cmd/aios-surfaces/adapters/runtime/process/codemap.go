package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/codemap"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type CodemapCommands struct {
	Env map[string]string
	CWD string
}

func (adapter CodemapCommands) env(key string) string {
	if runtime.GOOS == "windows" {
		for name, value := range adapter.Env {
			if strings.EqualFold(name, key) {
				return value
			}
		}
	}
	return adapter.Env[key]
}
func (adapter CodemapCommands) resolve(name string) string {
	extensions := []string{""}
	if runtime.GOOS == "windows" {
		raw := adapter.env("PATHEXT")
		if raw == "" {
			raw = ".COM;.EXE;.BAT;.CMD"
		}
		extensions = strings.Split(raw, ";")
	}
	for _, directory := range filepath.SplitList(adapter.env("PATH")) {
		if directory == "" {
			continue
		}
		if !filepath.IsAbs(directory) {
			directory = filepath.Join(adapter.CWD, directory)
		}
		for _, extension := range extensions {
			file := filepath.Join(directory, name+extension)
			info, err := os.Stat(file)
			if err != nil || info.IsDir() {
				continue
			}
			if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
				continue
			}
			return file
		}
	}
	return ""
}
func (adapter CodemapCommands) Exists(ctx context.Context, name string) bool {
	probe := "which"
	if runtime.GOOS == "windows" {
		probe = "where"
	}
	if adapter.resolve(probe) == "" {
		return false
	}
	result, err := adapter.Capture(ctx, probe, []string{name}, adapter.CWD)
	return err == nil && result.Status == 0
}
func cmdToken(value string) string { return `"` + strings.ReplaceAll(value, `"`, `\"`) + `"` }
func (adapter CodemapCommands) Capture(ctx context.Context, name string, args []string, cwd string) (codemap.CommandResult, error) {
	result := codemap.CommandResult{Status: -1}
	file := adapter.resolve(name)
	if file == "" {
		return result, &os.PathError{Op: "spawn", Path: name, Err: os.ErrNotExist}
	}
	keys := []string{}
	for key := range adapter.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	env := make([]string, 0, len(keys))
	for _, key := range keys {
		env = append(env, key+"="+adapter.Env[key])
	}
	spec := native.Spec{Path: file, Args: args, Cwd: cwd, Env: env}
	if runtime.GOOS == "windows" && (strings.EqualFold(filepath.Ext(file), ".cmd") || strings.EqualFold(filepath.Ext(file), ".bat")) {
		interpreter := adapter.env("COMSPEC")
		if interpreter == "" {
			interpreter = filepath.Join(adapter.env("SystemRoot"), "System32", "cmd.exe")
		}
		tokens := []string{cmdToken(file)}
		for _, arg := range args {
			tokens = append(tokens, cmdToken(arg))
		}
		line := strings.Join(tokens, " ")
		spec.Path = interpreter
		spec.Args = nil
		spec.WindowsCommandLine = cmdToken(interpreter) + ` /d /s /c "` + line + `"`
	}
	var stdout, stderr bytes.Buffer
	run, err := native.StartOwned(ctx, spec, nil, &stdout, &stderr)
	if err != nil {
		return result, err
	}
	termination, waitErr := run.Wait()
	result = codemap.CommandResult{Status: termination.ChildExit, Stdout: stdout.String(), Stderr: stderr.String(), ReadersJoined: termination.ReadersJoined, InputJoined: termination.InputJoined, OwnedTreeGone: termination.OwnedTreeGone}
	if !result.ReadersJoined || !result.InputJoined || !result.OwnedTreeGone || termination.CleanupError != nil {
		return result, errors.Join(waitErr, fmt.Errorf("owned codemap command did not settle: %s", termination.State))
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if termination.ChildExit < 0 {
		return result, waitErr
	}
	return result, nil
}
