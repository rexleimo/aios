package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	pluginentry "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry/plugin"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func main() {
	if process.Worker() {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	inv, err := entry.DefaultInvocation()
	if err == nil {
		args := os.Args[1:]
		if len(args) == 0 {
			err = fmt.Errorf("Surfaces requires a command")
		} else {
			switch args[0] {
			case "plugin":
				err = pluginentry.Run(ctx, args[1:], os.Stdout, pluginentry.Config{ProjectRoot: inv.ProjectRoot})
			case "mcp":
				err = entry.RunMCP(ctx, args[1:], inv, os.Stdout)
			case "sdk":
				err = entry.RunSDK(ctx, os.Stdin, os.Stdout)
			case "client-management":
				err = entry.RunClientManagement(ctx, args[1:], os.Stdout, entry.DefaultClientManagement())
			default:
				err = fmt.Errorf("unknown Surfaces command: %s", args[0])
			}
		}
	}
	if err != nil {
		var status interface{ ExitCode() int }
		code := 1
		if errors.As(err, &status) {
			code = status.ExitCode()
		}
		if err.Error() != "" {
			fmt.Fprintln(os.Stderr, err.Error())
		}
		os.Exit(code)
	}
}
