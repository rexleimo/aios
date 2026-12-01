// Package execution is the closed CLI/SDK adapter for the Go managed turn.
package execution

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type statusError struct {
	code    int
	message string
}

func (e *statusError) Error() string { return e.message }
func (e *statusError) ExitCode() int { return e.code }
func Run(ctx context.Context, mode string, args []string, input io.Reader, output, stderr io.Writer) (err error) {
	if mode == "ctx-agent-sdk" {
		if len(args) != 0 {
			return &statusError{1, "ctx-agent-sdk accepts one JSON request on stdin"}
		}
		raw, err := io.ReadAll(input)
		if err != nil {
			return err
		}
		result, err := turn.SDK(raw)
		if err != nil {
			return &statusError{1, err.Error()}
		}
		_, err = output.Write(append(result, '\n'))
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	caller := turn.LaunchContext{CWD: cwd, Env: os.Environ(), InstallRoot: os.Getenv("AIOS_EXEC_INSTALL_ROOT"), NodeExecutable: os.Getenv("AIOS_EXEC_NODE_EXECUTABLE")}
	if len(args) > 0 && turn.Member(args[0], []string{"workspace-init", "workspace-sync", "workspace-doctor", "workspace-view"}) {
		root, rootErr := ResolveWorkspace(ctx, caller)
		if rootErr != nil {
			return rootErr
		}
		owner := &lifecycle.Context{Workspace: root, Env: envMap(caller.Env)}
		defer owner.Close()
		result, err := owner.WorkspaceCommand(ctx, args[0])
		if err != nil {
			return &statusError{1, err.Error()}
		}
		raw, err := text16.MarshalIndent(result, "", "  ")
		if err != nil {
			return err
		}
		_, err = output.Write(append(raw, '\n'))
		return err
	}
	opts, err := turn.Parse(args)
	if diagnostic, ok := err.(interface{ Diagnostics() string }); ok {
		_, _ = io.WriteString(stderr, diagnostic.Diagnostics())
	}
	if err != nil {
		return &statusError{1, err.Error()}
	}
	if opts.Workspace == "" {
		opts.Workspace, err = ResolveWorkspace(ctx, caller)
		if err != nil {
			return err
		}
	}
	opts.Workspace, err = filepath.Abs(opts.Workspace)
	if err != nil {
		return err
	}
	if info, statErr := os.Stat(opts.Workspace); statErr != nil || !info.IsDir() {
		return &statusError{1, "--workspace is not a directory: " + opts.Workspace}
	}
	if opts.Project == "" {
		opts.Project = filepath.Base(opts.Workspace)
	}
	executor, err := (adapters.Factory{}).Open(adapters.Config{Workspace: opts.Workspace, Caller: caller, Output: output, Error: stderr})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, executor.Close()) }()
	result, err := executor.Run(ctx, turn.TurnInput{Options: opts, Caller: caller})
	if err != nil {
		return &statusError{1, err.Error()}
	}
	if result.ExitCode != 0 {
		return &statusError{result.ExitCode, ""}
	}
	return nil
}
func envMap(values []string) map[string]string {
	out := map[string]string{}
	for _, pair := range values {
		key, value, ok := strings.Cut(pair, "=")
		if ok {
			out[key] = value
		}
	}
	return out
}
