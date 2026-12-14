// Package cdp owns one cancellable CDP connection per operation. Its public
// boundary contains no WebSocket library types and no website policy.
package cdp

import (
	"context"
	"errors"
	"net/http"
	"time"
)

const MessageLimit = 1 << 24

var (
	ErrEndpoint = errors.New("CDP endpoint is invalid.")
	ErrCommand  = errors.New("CDP login failed.")
	ErrTimeout  = errors.New("Authentication request timed out.")
)

type Config struct {
	URL string
	// HTTPClient is an explicit constructor seam for owned routing/TLS fixtures.
	// Nil preserves normal environment/OS proxy resolution and TLS verification.
	HTTPClient *http.Client
	// CommandTimeout overrides the default 5s per-command deadline when positive.
	CommandTimeout time.Duration
}

func safe(ctx context.Context, err error) error {
	if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
		return ErrTimeout
	}
	return ErrCommand
}

func commandContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}
