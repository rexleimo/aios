package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func main() {
	prepareConsoleIO()
	if process.Worker() {
		return
	}
	commands := commandRegistry(os.Stdin, os.Stdout)
	if len(os.Args) < 2 {
		printUsage(commands)
		os.Exit(2)
	}
	selected, exists := commands[os.Args[1]]
	if !exists {
		printUsage(commands)
		os.Exit(2)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := runStandaloneCommand(ctx, selected, os.Args[2:])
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
