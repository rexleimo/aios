// Package capability declares the Console's narrow native invocation boundary.
// Composition supplies Go owner calls; this package contains no process authority.
package capability

import (
	"context"
	"fmt"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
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
func Parse(stdout string) j.Value {
	value, err := j.Parse([]byte(stdout))
	if err != nil {
		return j.Value{}
	}
	return value
}
func ParseLoose(stdout string) j.Value {
	text := j.Trim(stdout)
	if text == "" {
		return j.Value{Kind: j.Null}
	}
	value, err := j.Parse([]byte(text))
	if err != nil {
		return j.Obj(j.Field("raw", j.Str(Slice(text, 4000))))
	}
	return value
}
func Slice(text string, count int) string {
	units := text16.Units(text)
	if len(units) > count {
		units = units[:count]
	}
	return text16.FromUnits(units)
}
func JSON(ctx context.Context, p Port, args []string) j.Value {
	result := p.Execute(ctx, Request{Args: args, Timeout: 60 * time.Second, MaxBytes: 32 << 20})
	if result.Err != nil {
		return j.Obj(j.Field("ok", j.Bool(false)), j.Field("error", j.Str(fmt.Sprintf("cannot run aios %s: %s", join(args), result.Err))))
	}
	value, err := j.Parse([]byte(result.Stdout))
	if err != nil {
		return j.Obj(j.Field("ok", j.Bool(false)), j.Field("exitCode", j.Num(float64(result.ExitCode))), j.Field("error", j.Str(fmt.Sprintf("aios %s exited %d and printed non-JSON: %s %s", join(args), result.ExitCode, err, Slice(j.Trim(result.Stderr), 200)))))
	}
	return j.Obj(j.Field("ok", j.Bool(true)), j.Field("data", value), j.Field("exitCode", j.Num(float64(result.ExitCode))))
}
func join(args []string) string {
	text := ""
	for index, arg := range args {
		if index > 0 {
			text += " "
		}
		text += arg
	}
	return text
}
