package capability

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

// Executor binds to the existing shared process owner. It does not signal,
// discover, reparent or reap any child itself. Execution's admitted join repair
// is a separate prerequisite; legacy cleanup is not evidence of tree proof.
type Executor struct {
	Binary, Cwd string
	Env         []string
	Inspect     func() error
}
type output struct {
	mu       sync.Mutex
	bytes    bytes.Buffer
	limit    int
	channel  string
	emit     func(string, string)
	overflow bool
}

func decodeUTF8(raw []byte) string {
	return strings.ToValidUTF8(string(raw), "\uFFFD")
}

func (o *output) Write(raw []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.limit > 0 && o.bytes.Len()+len(raw) > o.limit {
		o.overflow = true
		return 0, fmt.Errorf("capability output exceeds limit")
	}
	_, _ = o.bytes.Write(raw)
	if o.emit != nil {
		o.emit(o.channel, decodeUTF8(raw))
	}
	return len(raw), nil
}

func (e Executor) Port() Port {
	return Port{
		Identity:  e.Binary,
		Available: e.Inspect,
		Run:       func(ctx context.Context, request Request) Result { return e.run(ctx, request, nil) },
		Stream: func(ctx context.Context, request Request, emit func(string, string)) Result {
			return e.run(ctx, request, emit)
		},
	}
}

func (e Executor) run(ctx context.Context, request Request, emit func(string, string)) Result {
	if e.Inspect == nil {
		return Result{ExitCode: 1, Err: fmt.Errorf("canonical native runtime identity unavailable")}
	}
	if err := e.Inspect(); err != nil {
		return Result{ExitCode: 1, Err: err}
	}
	if request.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, request.Timeout)
		defer cancel()
	}
	env := append([]string{}, e.Env...)
	for key, value := range request.Env {
		kept := env[:0]
		for _, entry := range env {
			candidate, _, _ := strings.Cut(entry, "=")
			if !strings.EqualFold(candidate, key) {
				kept = append(kept, entry)
			}
		}
		env = append(kept, key+"="+value)
	}
	stdout, stderr := &output{limit: request.MaxBytes, channel: "stdout", emit: emit}, &output{limit: request.MaxBytes, channel: "stderr", emit: emit}
	command, cleanup, err := process.Start(ctx, process.Spec{Path: e.Binary, Args: append([]string{"cli"}, request.Args...), Cwd: e.Cwd, Env: env}, stdout, stderr)
	if err != nil {
		return Result{ExitCode: 1, Err: err}
	}
	defer cleanup()
	err = command.Wait()
	result := Result{Stdout: decodeUTF8(stdout.bytes.Bytes()), Stderr: decodeUTF8(stderr.bytes.Bytes())}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			result.ExitCode = exit.ExitCode()
		} else {
			result.ExitCode, result.Err = 1, err
		}
	}
	if ctx.Err() != nil {
		result.ExitCode, result.Err = 1, ctx.Err()
	}
	if stdout.overflow || stderr.overflow {
		result.ExitCode, result.Err = 1, fmt.Errorf("capability output exceeds limit")
	}
	return result
}

var _ io.Writer = (*output)(nil)
