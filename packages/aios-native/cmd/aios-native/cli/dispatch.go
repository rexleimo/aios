// Package cli hosts the public command-line frontend separately from MCP entrypoints.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	execution "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/execution"
	harness "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/harness"
	team "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	workflow "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/workflow"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/filesystem"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/standards"
	surfacescli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces"
	surfaceentry "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	pluginentry "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry/plugin"
	surfacegrammar "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/wire/cli"
)

type commandError struct{ cause error }

func (e *commandError) Error() string { return e.cause.Error() }
func (e *commandError) Unwrap() error { return e.cause }
func (e *commandError) ExitCode() int { return 1 }

// Run receives explicit CLI arguments; it never interprets a no-argument MCP
// entry as a command family or delegates missing backend commands to Node.
func Run(ctx context.Context, args []string, input io.Reader, output, stderr io.Writer) error {
	if len(args) == 0 {
		_, err := fmt.Fprintln(output, "Usage: aios-native cli memo [--workspace PATH] <command> [args...]")
		return err
	}
	// Execution retains caller CWD and resolves its workspace before the generic
	// CLI project-root resolver. Parent composes this hunk with other families.
	if args[0] == "ctx-agent" || args[0] == "ctx-agent-sdk" {
		return execution.Run(ctx, args[0], args[1:], input, output, stderr)
	}
	workspace, err := projectRoot()
	if err == nil {
		install := os.Getenv("AIOS_ROOT_DIR")
		if install == "" {
			install = workspace
		}
		if handled, rootErr := surfacescli.Root(args, install, output); handled {
			if rootErr == nil {
				return nil
			}
			return &commandError{cause: rootErr}
		}
		switch args[0] {
		case "team", "orchestrate", "work", "collaboration-sdk":
			err = team.Run(ctx, args[0], args[1:], input, team.Config{Workspace: workspace, Output: output, Error: stderr})
		case "harness":
			err = harness.Run(ctx, args[1:], harness.Config{Output: output})
		case "plugin":
			err = pluginentry.Run(ctx, args[1:], output, pluginentry.Config{ProjectRoot: workspace})
		case "mcp":
			invocation, invocationErr := surfaceentry.DefaultInvocation()
			if invocationErr != nil {
				err = invocationErr
			} else {
				invocation.ProjectRoot = workspace
				if install := os.Getenv("AIOS_ROOT_DIR"); install != "" {
					invocation.RootDir = install
				}
				err = surfaceentry.RunMCP(ctx, args[1:], invocation, output)
			}
		case "surfaces-sdk":
			err = surfaceentry.RunSDK(ctx, input, output)
		case "init", "setup", "uninstall", "update", "doctor", "verify":
			terminalInput, _ := input.(io.ReadCloser)
			err = surfacescli.Run(ctx, args[0], args[1:], surfacescli.Config{ProjectRoot: workspace, InstallRoot: os.Getenv("AIOS_ROOT_DIR"), Input: terminalInput, Output: output, Error: stderr})
		case "private-file":
			err = filesystem.Run(ctx, args[1:], input, output)
		case "workflow":
			err = workflow.RunWorkflow(ctx, args[1:], workflow.Config{WorkspaceRoot: workspace, Input: input, Output: output, Error: stderr})
		case "workflow-recipes":
			err = workflow.RunParsedWorkflow(ctx, workflow.Config{WorkspaceRoot: workspace, Input: input, Output: output, Error: stderr})
		case "workflow-sdk":
			err = workflow.RunSDK(ctx, workflow.Config{WorkspaceRoot: workspace, Input: input, Output: output, Error: stderr})
		case "workflow-plan":
			err = workflow.RunParsedPlan(ctx, workflow.Config{WorkspaceRoot: workspace, Input: input, Output: output, Error: stderr})
		case "workflow-mcp":
			err = workflow.RunMCP(ctx, workflow.Config{WorkspaceRoot: workspace, Input: input, Output: output, Error: stderr})
		case "plan":
			err = workflow.Run(ctx, args[1:], workflow.Config{WorkspaceRoot: workspace, Input: input, Output: output, Error: stderr})
		case "memo":
			err = memo.Run(ctx, args[1:], memo.Config{WorkspaceRoot: workspace, Output: output, Error: stderr})
		case "standards":
			err = standards.Run(ctx, args[1:], standards.Config{WorkspaceRoot: workspace, Output: output, Error: stderr})
		default:
			err = fmt.Errorf("Native CLI command not implemented: %s", args[0])
		}
	}
	if err == nil {
		return nil
	}
	// The inherited root CLI exits 1 for Commander usage failures. The SDK and
	// companion retain the grammar's typed UsageError and its own exit contract.
	var usage *surfacegrammar.UsageError
	if errors.As(err, &usage) {
		return &commandError{cause: err}
	}
	var status interface{ ExitCode() int }
	if errors.As(err, &status) {
		return err
	}
	return &commandError{cause: err}
}

func projectRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	// Production CLI uses a usable AIOS_PROJECT_ROOT before cwd. Memo's explicit
	// workspace option is applied by its parser after this default is selected.
	raw := strings.TrimFunc(os.Getenv("AIOS_PROJECT_ROOT"), func(r rune) bool {
		return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r)
	})
	if raw != "" {
		if !filepath.IsAbs(raw) {
			raw = filepath.Join(cwd, raw)
		}
		if info, err := os.Stat(raw); err == nil && info.IsDir() {
			return filepath.Clean(raw), nil
		}
	}
	return cwd, nil
}
