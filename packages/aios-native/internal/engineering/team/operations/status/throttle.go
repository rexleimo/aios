package status

import (
	"context"
	"sync"
	"time"
)

type Render func(context.Context) (string, error)
type refresh struct {
	done   chan struct{}
	output string
	err    error
}
type Throttle struct {
	Render      Render
	Interval    time.Duration
	Now         func() time.Time
	mu          sync.Mutex
	hasValue    bool
	lastOutput  string
	lastRefresh time.Time
	pending     *refresh
}

func (t *Throttle) Read(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	now := time.Now
	if t.Now != nil {
		now = t.Now
	}
	interval := t.Interval
	if interval < time.Millisecond {
		interval = time.Millisecond
	}
	t.mu.Lock()
	if t.hasValue && now().Sub(t.lastRefresh) < interval {
		out := t.lastOutput
		t.mu.Unlock()
		return out, nil
	}
	if pending := t.pending; pending != nil {
		t.mu.Unlock()
		select {
		case <-pending.done:
			return pending.output, pending.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	pending := &refresh{done: make(chan struct{})}
	t.pending = pending
	t.mu.Unlock()
	output, err := t.Render(ctx)
	t.mu.Lock()
	if err == nil {
		t.hasValue, t.lastOutput, t.lastRefresh = true, output, now()
	}
	pending.output, pending.err = output, err
	t.pending = nil
	close(pending.done)
	t.mu.Unlock()
	return output, err
}
