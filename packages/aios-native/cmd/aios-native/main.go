package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func isDirectAIOSBinary(argv0 string) bool {
	base := strings.TrimSuffix(strings.ToLower(filepath.Base(argv0)), ".exe")
	return base == "aios"
}

func resolveEntrypoint(args []string, commands map[string]command) (command, []string, bool) {
	if len(args) > 0 && isDirectAIOSBinary(args[0]) {
		cliArgs := args[1:]
		if len(cliArgs) == 0 {
			cliArgs = []string{"--help"}
		}
		selected, ok := commands["cli"]
		return selected, cliArgs, ok
	}
	if len(args) < 2 {
		return command{}, nil, false
	}
	selected, ok := commands[args[1]]
	return selected, args[2:], ok
}

func main() {
	prepareConsoleIO()
	if process.Worker() {
		return
	}
	commands := commandRegistry(os.Stdin, os.Stdout)
	selected, args, exists := resolveEntrypoint(os.Args, commands)
	if !exists {
		printUsage(commands)
		os.Exit(2)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := runStandaloneCommand(ctx, selected, args)
	if err != nil {
		var usage *usageError
		if errors.As(err, &usage) {
			fmt.Fprintln(os.Stderr, usage.Error())
			os.Exit(2)
		}
		var commandStatus interface{ ExitCode() int }
		if errors.As(err, &commandStatus) {
			if message := err.Error(); message != "" {
				fmt.Fprintln(os.Stderr, message)
			}
			os.Exit(commandStatus.ExitCode())
		}
		var cliFailure *cliCommandError
		if errors.As(err, &cliFailure) {
			fmt.Fprintln(os.Stderr, cliFailure.Error())
			os.Exit(1)
		}
		logger.Error("native command stopped", "error", err)
		os.Exit(1)
	}
}
