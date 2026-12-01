//go:build !windows

package shell

import (
	"context"
	"io"
	"os/exec"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func start(ctx context.Context, request Request, stdout, stderr io.Writer) (*exec.Cmd, func(), error) {
	return process.Start(ctx, process.Spec{
		Path: "/bin/sh", Args: []string{"-c", request.Command}, Cwd: request.Cwd,
	}, stdout, stderr)
}
