package status

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// ErrStopped is an explicit operator/UI stop. Context cancellation remains an
// original context error; native timers stop before the loop returns.
var ErrStopped = errors.New("watch stopped")

type NativeLoop struct {
	Output, Error io.Writer
	Env           map[string]string
	TTY           func() bool
	Wait          func(context.Context, time.Duration) error
}

func (n NativeLoop) Watch(ctx context.Context, render Render, options j.Value) (exit int, returned error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if render == nil {
		return 0, errors.New("watchRenderLoop requires a render() function")
	}
	output, stderr := n.Output, n.Error
	if output == nil {
		output = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	tty := false
	if n.TTY != nil {
		tty = n.TTY()
	} else if file, ok := output.(*os.File); ok {
		if info, err := file.Stat(); err == nil {
			tty = info.Mode()&os.ModeCharDevice != 0
		}
	}
	if !tty && !allowsCI(n.Env) {
		_, err := io.WriteString(stderr, "Watch mode requires a TTY (or CI=1).\n")
		return 1, err
	}
	if _, err := io.WriteString(output, "\x1b[?25l"); err != nil {
		return 0, err
	}
	defer func() {
		_, err := io.WriteString(output, "\x1b[?25h\x1b[2J\x1b[H")
		if err != nil {
			returned = errors.Join(returned, err)
		}
	}()
	interval := 1000.0
	if finite(options.Get("intervalMs")) {
		interval = options.Get("intervalMs").Num
		if interval < 250 {
			interval = 250
		}
	}
	adaptive := options.Get("adaptiveInterval")
	if !object(adaptive) || adaptive.Get("enabled").Kind == j.Boolean && !adaptive.Get("enabled").Bool {
		adaptive = j.Value{Kind: j.Null}
	}
	current := interval
	if object(adaptive) {
		minimum := clampInterval(adaptive.Get("minIntervalMs"), interval)
		maximum := clampInterval(adaptive.Get("maxIntervalMs"), minimum)
		if maximum < minimum {
			maximum = minimum
		}
		copy := clone(adaptive)
		copy.Set("minIntervalMs", j.Num(minimum))
		copy.Set("maxIntervalMs", j.Num(maximum))
		adaptive = copy
		current = minimum
	}
	var ticker *time.Ticker
	if n.Wait == nil && !object(adaptive) {
		ticker = time.NewTicker(duration(interval))
		defer ticker.Stop()
	}
	wait := func(delay time.Duration) error {
		if n.Wait != nil {
			return n.Wait(ctx, delay)
		}
		if ticker != nil {
			select {
			case <-ticker.C:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	first := true
	previous := ""
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		text, err := render(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return 0, err
			}
			if _, writeErr := fmt.Fprintf(stderr, "Watch render failed: %s\n", text16.UTF8(err.Error())); writeErr != nil {
				return 1, writeErr
			}
			return 1, nil
		}
		changed := first || text != previous
		if changed {
			clear := "\x1b[H"
			if first {
				clear = "\x1b[2J\x1b[H"
			}
			if _, err = io.WriteString(output, clear+text16.UTF8(text)+"\x1b[K\n\x1b[J"); err != nil {
				return 0, err
			}
			previous, first = text, false
		}
		if object(adaptive) {
			step := clone(adaptive)
			step.Set("changed", j.Bool(changed))
			current = NextInterval(j.Num(current), step)
		}
		if err = wait(duration(current)); err != nil {
			if errors.Is(err, ErrStopped) {
				return 0, nil
			}
			return 0, err
		}
	}
}
