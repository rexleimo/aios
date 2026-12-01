// Package debug implements the existing debug-hub argv contract in Go.
package debug

import (
	"context"
	"fmt"
	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
)

type exitError struct {
	cause  error
	status int
}

func (e *exitError) Error() string {
	if e.cause == nil {
		return ""
	}
	return e.cause.Error()
}
func (e *exitError) ExitCode() int { return e.status }
func Run(parent context.Context, args []string, input io.ReadCloser, output, stderr io.Writer) error {
	cwd, e := os.Getwd()
	if e != nil {
		return &exitError{e, 1}
	}
	// Capture invocation semantics before moving resident CWD away from install.
	home, e := os.UserHomeDir()
	if e != nil {
		return &exitError{e, 1}
	}
	data := filepath.Join(home, ".debug-hub")
	if e = os.Chdir(home); e != nil {
		return &exitError{e, 1}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	done := make(chan struct{})
	joined := make(chan struct{})
	var status atomic.Int32
	go func() {
		defer close(joined)
		select {
		case sig := <-signals:
			code := int32(143)
			if sig == os.Interrupt {
				code = 130
			}
			status.Store(code)
			cancel()
		case <-parent.Done():
			// main's shared signal context can be delivered before this listener.
			select {
			case sig := <-signals:
				code := int32(143)
				if sig == os.Interrupt {
					code = 130
				}
				status.Store(code)
			default:
			}
			cancel()
		case <-done:
		}
	}()
	e = app.Run(ctx, app.Invocation{Args: args, Input: input, Output: output, Error: stderr, Cwd: cwd, DataDir: data})
	close(done)
	<-joined
	if code := status.Load(); code != 0 {
		return &exitError{status: int(code)}
	}
	if e != nil {
		return &exitError{fmt.Errorf("Failed to start debug-hub: %w", e), 1}
	}
	return nil
}
