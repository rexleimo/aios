package main

import (
	"context"
	"io"
	"os"

	"github.com/rexleimo/aios/packages/aios-native/internal/interception"
)

func runInterception(ctx context.Context, args []string, input io.ReadCloser, output io.Writer) error {
	if len(args) == 0 {
		return &usageError{command: "interception <tool-result|tools-list|observe-tool-call|shrink|mcp-response> [--workspace PATH]"}
	}
	operation := args[0]
	switch operation {
	case "tool-result", "tools-list", "observe-tool-call", "shrink", "mcp-response":
	default:
		return &usageError{command: "interception <tool-result|tools-list|observe-tool-call|shrink|mcp-response> [--workspace PATH]"}
	}
	workspace, err := os.Getwd()
	if err != nil {
		return err
	}
	if len(args) != 1 {
		if len(args) != 3 || args[1] != "--workspace" {
			return &usageError{command: "interception " + operation + " [--workspace PATH]"}
		}
		workspace = args[2]
	}
	stop := context.AfterFunc(ctx, func() { _ = input.Close() })
	defer stop()
	data, err := io.ReadAll(input)
	if err != nil {
		return err
	}
	result, err := interception.Transform(ctx, operation, data, workspace)
	if err != nil {
		return err
	}
	if _, err := output.Write(result); err != nil {
		return err
	}
	_, err = io.WriteString(output, "\n")
	return err
}
