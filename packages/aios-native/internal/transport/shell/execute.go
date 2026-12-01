package shell

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"time"
)

const OutputLimit = 8 * 1024 * 1024

type Request struct {
	Command string  `json:"command"`
	Cwd     string  `json:"cwd"`
	Timeout float64 `json:"timeout"`
}

type Result struct {
	Stdout    string
	Stderr    string
	ExitCode  int
	TimedOut  bool
	Cancelled bool
	Truncated bool
}

// 中文注释：达到保留上限后仍持续排空管道，避免子进程因输出背压卡住。
type output struct {
	mu        sync.Mutex
	remaining int
	truncated bool
	stdout    []byte
	stderr    []byte
}

type stream struct {
	output *output
	stderr bool
}

func (s stream) Write(p []byte) (int, error) {
	o := s.output
	o.mu.Lock()
	defer o.mu.Unlock()
	n := min(len(p), o.remaining)
	if s.stderr {
		o.stderr = append(o.stderr, p[:n]...)
	} else {
		o.stdout = append(o.stdout, p[:n]...)
	}
	o.remaining -= n
	o.truncated = o.truncated || n < len(p)
	return len(p), nil
}

func timeout(value float64) time.Duration {
	if value == 0 {
		value = 120000
	}
	return time.Duration(max(1000, min(value, 300000))) * time.Millisecond
}

func Execute(parent context.Context, request Request) Result {
	ctx, cancel := context.WithTimeout(parent, timeout(request.Timeout))
	defer cancel()
	out := &output{remaining: OutputLimit}
	cmd, cleanup, err := start(ctx, request, stream{output: out}, stream{output: out, stderr: true})
	if err != nil {
		if ctx.Err() != nil {
			return Result{ExitCode: -1, TimedOut: errors.Is(ctx.Err(), context.DeadlineExceeded), Cancelled: errors.Is(ctx.Err(), context.Canceled)}
		}
		return Result{ExitCode: 1, Stderr: err.Error()}
	}
	defer cleanup()
	err = cmd.Wait()
	result := Result{Stdout: string(out.stdout), Stderr: string(out.stderr), Truncated: out.truncated}
	if ctx.Err() != nil {
		result.ExitCode = -1
		result.TimedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
		result.Cancelled = !result.TimedOut
	} else if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			result.ExitCode = exit.ExitCode()
		} else {
			result.ExitCode = 1
			result.Stderr += fmt.Sprintf("\ncommand wait failed: %v", err)
		}
	}
	return result
}
