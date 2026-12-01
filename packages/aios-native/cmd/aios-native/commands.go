package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	nativecli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli"
	debugcli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/debug"
	contextcli "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/cli"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/wire/embedding"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/browser"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/gateway"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell"
)

type command struct {
	service bool
	run     func(context.Context, []string) error
}

type usageError struct{ command string }

func (e *usageError) Error() string { return "Usage: aios-native " + e.command }

// Existing CLI surfaces print their public error message without MCP diagnostics.
type cliCommandError struct{ cause error }

func (e *cliCommandError) Error() string { return e.cause.Error() }
func (e *cliCommandError) Unwrap() error { return e.cause }

func commandRegistry(input io.ReadCloser, output io.Writer) map[string]command {
	commands := map[string]command{
		"debug-hub": {service: true, run: func(ctx context.Context, args []string) error {
			return debugcli.Run(ctx, args, input, output, os.Stderr)
		}},
		"debug-hub-api": {run: func(ctx context.Context, args []string) error { return embedding.Run(ctx, args, input, output) }},
		"auth": {service: true, run: func(ctx context.Context, args []string) error {
			if len(args) != 0 {
				return &usageError{command: "auth"}
			}
			service, err := auth.NewService(auth.DefaultConfig())
			if err != nil {
				return err
			}
			return mcp.ServeService(ctx, input, output, service)
		}},
		"browser": {service: true, run: func(ctx context.Context, args []string) error {
			if len(args) != 0 {
				return &usageError{command: "browser"}
			}
			service, cleanup, err := browser.NewService(browser.Config{
				WorkspaceRoot: os.Getenv("AIOS_WORKSPACE_ROOT"),
			})
			if err != nil {
				return err
			}
			defer cleanup()
			return mcp.ServeService(ctx, input, output, service)
		}},
		"cred": {run: func(ctx context.Context, args []string) error {
			return auth.RunCLI(ctx, args, auth.DefaultConfig(), output, os.Stderr)
		}},
		"cli": {run: func(ctx context.Context, args []string) error {
			return nativecli.Run(ctx, args, input, output, os.Stderr)
		}},
		"contextdb": {run: func(ctx context.Context, args []string) error {
			if err := contextcli.Run(ctx, args, output); err != nil {
				return &cliCommandError{cause: err}
			}
			return nil
		}},
		"shell": {service: true, run: func(ctx context.Context, args []string) error {
			if len(args) != 0 {
				return &usageError{command: "shell"}
			}
			return mcp.Serve(ctx, input, output, shell.Execute)
		}},
		"memory": {service: true, run: func(ctx context.Context, args []string) error {
			if len(args) != 0 {
				return &usageError{command: "memory"}
			}
			service, err := memory.NewService(os.Getenv("AIOS_WORKSPACE_ROOT"))
			if err != nil {
				return err
			}
			service, err = mcp.ComposeMemory(service)
			if err != nil {
				return err
			}
			return mcp.ServeService(ctx, input, output, service)
		}},
		"rex-api": {run: func(ctx context.Context, args []string) error {
			return runRexAPI(ctx, args, input, output)
		}},
		"gateway": {service: true, run: func(ctx context.Context, args []string) error {
			return gateway.RunCLI(ctx, args, output, os.Stderr)
		}},
	}
	commands["capabilities"] = command{run: func(_ context.Context, args []string) error {
		if len(args) != 0 {
			return &usageError{command: "capabilities"}
		}
		services := []string{}
		for name, entry := range commands {
			if entry.service {
				services = append(services, name)
			}
		}
		sort.Strings(services)
		return json.NewEncoder(output).Encode(map[string]any{
			"schemaVersion": 1, "runtime": "aios-native", "services": services, "commands": commandNames(commands),
		})
	}}
	return commands
}

func commandNames(commands map[string]command) []string {
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func printUsage(commands map[string]command) {
	fmt.Fprintln(os.Stderr, "Usage: aios-native <"+strings.Join(commandNames(commands), "|")+">")
}
