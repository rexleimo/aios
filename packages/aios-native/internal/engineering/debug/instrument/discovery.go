// Package instrument owns recorded-file cleanup and shell-free discovery.
package instrument

import (
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Invocation struct {
	Program     string
	Args        []string
	Cwd         string
	Timeout     time.Duration
	MaxBuffer   int
	WindowsHide bool
	Shell       bool
}
type Result struct {
	Stdout   []byte
	ExitCode int
	Failed   bool
}
type Executor func(context.Context, Invocation) Result

func Discovery(ctx context.Context, id, workspace, cwd string, execute Executor) []string {
	if runtime.GOOS != "windows" && !balanced("grep -rl 'DH:"+id+"' '"+workspace+"' --include='*.ts'") {
		return []string{}
	}
	if execute == nil {
		execute = Execute
	}
	r := execute(ctx, Invocation{Program: "grep", Args: []string{"-rl", "--include=*.ts", "--include=*.tsx", "--include=*.js", "--include=*.jsx", "--include=*.py", "--include=*.go", "--include=*.rs", "-e", "DH:" + id, "--", workspace}, Cwd: cwd, Timeout: 10000 * time.Millisecond, MaxBuffer: 1048576, WindowsHide: true, Shell: false})
	if r.Failed {
		return []string{}
	}
	out := text16.TrimSpace(text16.DecodeUTF8(r.Stdout))
	if out == "" {
		return []string{}
	}
	return strings.Split(out, "\n")
}

// Only recognizes deterministic quote syntax failures of the historical fixed
// template. No expansion, command lookup or evaluation occurs.
func balanced(s string) bool {
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' || c == '`' {
			quote = c
		}
	}
	return quote == 0 && !escaped
}

type capture struct {
	mu       sync.Mutex
	data     []byte
	limit    int
	overflow bool
	cancel   context.CancelFunc
}

func (c *capture) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(b)
	if len(c.data)+n > c.limit {
		c.overflow = true
		c.cancel()
		return n, nil
	}
	c.data = append(c.data, b...)
	return n, nil
}
func Execute(ctx context.Context, in Invocation) Result {
	ctx, cancel := context.WithTimeout(ctx, in.Timeout)
	defer cancel()
	out, errout := &capture{limit: in.MaxBuffer, cancel: cancel}, &capture{limit: in.MaxBuffer, cancel: cancel}
	command, cleanup, e := process.Start(ctx, process.Spec{Path: in.Program, Args: in.Args, Cwd: in.Cwd, Env: os.Environ()}, out, errout)
	if e != nil {
		return Result{Failed: true}
	}
	e = command.Wait()
	cleanup()
	code := 0
	if e != nil {
		var exit *exec.ExitError
		if errors.As(e, &exit) {
			code = exit.ExitCode()
		} else {
			return Result{Failed: true}
		}
	}
	return Result{Stdout: out.data, ExitCode: code, Failed: out.overflow || errout.overflow || ctx.Err() != nil}
}

var _ io.Writer = (*capture)(nil)
