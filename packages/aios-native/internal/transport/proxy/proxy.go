// Package proxy relays newline-delimited MCP without owning interception policy.
package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

// Config keeps launch context independent from the callback's storage context.
// Run owns Input. Transform should observe cancellation and preserve protocol data.
type Config struct {
	Spec      process.Spec
	Input     io.ReadCloser
	Output    io.Writer
	Error     io.Writer
	Transform func(context.Context, []byte, []byte) ([]byte, error)
	Normalize func([]byte) ([]byte, error)
	Start     func(context.Context) (*Upstream, error)
}

const eofGrace = time.Second

type relay struct {
	ctx     context.Context
	config  Config
	output  *lineWriter
	errors  *lineWriter
	pending pendingRequests
	failure chan error
	tasks   sync.WaitGroup // Only the upstream reader adds; it closes before Wait.
}

// Run preserves arbitrary frame sizes and owns the upstream process tree. EOF
// grants one second for final responses; upstream death never waits for stdin.
func Run(ctx context.Context, config Config) (err error) {
	if config.Input == nil || config.Output == nil {
		return errors.New("proxy input and output are required")
	}
	defer config.Input.Close()
	if config.Error == nil {
		config.Error = io.Discard
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	r := &relay{ctx: ctx, config: config, output: &lineWriter{writer: config.Output},
		errors: &lineWriter{writer: config.Error}, failure: make(chan error, 4)}
	r.pending.values = make(map[requestID][]byte)
	defer func() {
		if err != nil {
			_, _ = fmt.Fprintf(r.errors, "[aios-mcp-proxy] %v\n", err)
		}
	}()
	upstream, err := r.start()
	if err != nil {
		return fmt.Errorf("upstream failed: %w", err)
	}
	wait := make(chan error, 1)
	go func() { wait <- upstream.Wait() }()
	inputDone, readDone, tasksDone := make(chan error, 1), make(chan error, 1), make(chan struct{})
	inputExit, readerExit, tasksExit := make(chan struct{}), make(chan struct{}), tasksDone
	go func() {
		inputDone <- r.readClient(upstream.Input)
		_ = upstream.Input.Close()
		close(inputExit)
	}()
	go func() {
		readDone <- r.readUpstream(upstream.Output)
		close(readerExit)
		r.tasks.Wait()
		close(tasksDone)
	}()
	processFinished := false
	defer func() {
		r.output.stopped.Store(true)
		cancel()
		_ = config.Input.Close()
		_ = upstream.Input.Close()
		_ = upstream.Output.Close()
		upstream.Close()
		// Release any blocked protocol write on cancellation or transport failure.
		if err != nil {
			if closer, ok := config.Output.(io.Closer); ok {
				_ = closer.Close()
			}
		}
		if !processFinished {
			<-wait
		}
		<-inputExit
		<-readerExit
		// Cancellation cannot forcibly interrupt an injected callback's filesystem
		// operation. Retire protocol writes immediately and bound its drain time.
		drain := time.NewTimer(100 * time.Millisecond)
		defer drain.Stop()
		select {
		case <-tasksExit:
		case <-drain.C:
		}
	}()
	var deadline <-chan time.Time
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	startGrace := func() {
		if timer == nil {
			timer = time.NewTimer(eofGrace)
			deadline = timer.C
		}
	}
	var processErr error
	readerFinished, transformsFinished := false, false
	for {
		if processFinished && readerFinished && transformsFinished {
			select {
			case err := <-r.failure:
				return err
			default:
			}
			if processErr != nil {
				return fmt.Errorf("upstream failed: %w", processErr)
			}
			if r.pending.count() != 0 {
				return errors.New("upstream closed with pending requests")
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-r.failure:
			return err
		case err := <-inputDone:
			inputDone = nil
			if err != nil && !readerFinished && !processFinished {
				return fmt.Errorf("client input: %w", err)
			}
			startGrace()
		case err := <-readDone:
			readDone, readerFinished = nil, true
			if err != nil {
				return fmt.Errorf("upstream output: %w", err)
			}
			_ = config.Input.Close()
			_ = upstream.Input.Close()
			startGrace()
		case <-tasksDone:
			tasksDone, transformsFinished = nil, true
		case processErr = <-wait:
			processFinished = true
			wait = nil
			upstream.Close()
			_ = config.Input.Close()
			_ = upstream.Input.Close()
			startGrace()
		case <-deadline:
			return errors.New("upstream did not settle within EOF grace")
		}
	}
}

func (r *relay) fail(err error) {
	select {
	case r.failure <- err:
	case <-r.ctx.Done():
	}
}
