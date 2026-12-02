// Package capability declares the Console's narrow native invocation boundary.
// Composition supplies Go owner calls; this package contains no process authority.
package capability

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Request struct {
	Args     []string
	Env      map[string]string
	Timeout  time.Duration
	MaxBytes int
}
type Result struct {
	ExitCode       int
	Stdout, Stderr string
	Err            error
}
type Run func(context.Context, Request) Result
type Stream func(context.Context, Request, func(string, string)) Result
type Port struct {
	Run              Run
	Stream           Stream
	ClientManagement Run
	Available        func() error
	Identity         string
}

func (p Port) Execute(ctx context.Context, request Request) Result {
	if p.Run == nil {
		return Result{ExitCode: 1, Err: fmt.Errorf("native capability owner unavailable")}
	}
	return p.Run(ctx, request)
}

func (p Port) Check() error {
	if p.Available == nil {
		return fmt.Errorf("native capability owner unavailable")
	}
	return p.Available()
}

func Parse(stdout string) any {
	var value any
	if err := json.Unmarshal([]byte(stdout), &value); err != nil {
		return nil
	}
	return value
}

func ParseLoose(stdout string) any {
	text := strings.TrimSpace(stdout)
	if text == "" {
		return nil
	}
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return map[string]any{"raw": Slice(text, 4000)}
	}
	return value
}

func Slice(text string, count int) string {
	if count <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) > count {
		return string(runes[:count])
	}
	return text
}

func JSON(ctx context.Context, p Port, args []string) map[string]any {
	result := p.Execute(ctx, Request{Args: args, Timeout: 60 * time.Second, MaxBytes: 32 << 20})
	if result.Err != nil {
		return map[string]any{
			"ok":    false,
			"error": fmt.Sprintf("cannot run aios %s: %s", strings.Join(args, " "), result.Err),
		}
	}
	var value any
	if err := json.Unmarshal([]byte(result.Stdout), &value); err != nil {
		return map[string]any{
			"ok":       false,
			"exitCode": result.ExitCode,
			"error":    fmt.Sprintf("aios %s exited %d and printed non-JSON: %s %s", strings.Join(args, " "), result.ExitCode, err, Slice(strings.TrimSpace(result.Stderr), 200)),
		}
	}
	return map[string]any{
		"ok":       true,
		"data":     value,
		"exitCode": result.ExitCode,
	}
}
