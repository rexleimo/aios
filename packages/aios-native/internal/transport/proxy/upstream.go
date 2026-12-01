package proxy

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

// Upstream permits the built-in Shell to reuse this relay without launching a
// second native runtime. Close stops owned work, leaving buffered Output readable;
// Run closes Input and Output. Wait is called once and Close must be idempotent.
type Upstream struct {
	Input  io.WriteCloser
	Output io.ReadCloser
	Wait   func() error
	Close  func()
}

func (r *relay) start() (*Upstream, error) {
	if r.config.Start == nil {
		return startProcess(r.ctx, r.config.Spec, r.errors)
	}
	upstream, err := r.config.Start(r.ctx)
	if err == nil && (upstream == nil || upstream.Input == nil || upstream.Output == nil || upstream.Wait == nil || upstream.Close == nil) {
		err = errors.New("incomplete upstream factory result")
	}
	if err != nil && upstream != nil {
		if upstream.Input != nil {
			_ = upstream.Input.Close()
		}
		if upstream.Output != nil {
			_ = upstream.Output.Close()
		}
		if upstream.Close != nil {
			upstream.Close()
		}
	}
	return upstream, err
}

func startProcess(ctx context.Context, spec process.Spec, stderr io.Writer) (*Upstream, error) {
	inputR, inputW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outputR, outputW, err := os.Pipe()
	if err != nil {
		_ = inputR.Close()
		_ = inputW.Close()
		return nil, err
	}
	cmd, cleanup, err := process.StartStream(ctx, spec, inputR, outputW, stderr)
	_ = outputW.Close() // Only the upstream owns the write end after startup.
	if err != nil {
		_ = inputR.Close()
		_ = inputW.Close()
		_ = outputR.Close()
		return nil, err
	}
	return &Upstream{Input: inputW, Output: outputR, Wait: cmd.Wait, Close: cleanup}, nil
}
