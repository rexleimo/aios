package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/transports"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"sync"
	"time"
)

// PiTurns reuses the canonical duplex process, resetting Pi context each turn.
// Serial execution and Close share one barrier; no previous process is reused
// after a transport error, and a failed cleanup cannot become retryable success.
type PiTurns struct {
	*ManagedTurns
	Invocation clients.Invocation
	mu         sync.Mutex
	session    *transports.PiSession
}

func (p *PiTurns) dispose() error {
	session := p.session
	p.session = nil
	if session != nil {
		return session.Dispose()
	}
	return nil
}
func (p *PiTurns) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.dispose()
}
func (p *PiTurns) Execute(ctx context.Context, in TurnInput) (Turn, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ManagedTurns == nil || p.Compression == nil {
		return Turn{}, errors.New("canonical Pi outer compression binding required")
	}
	if in.Provider != "pi" {
		return Turn{}, errors.New("Pi RPC requires provider pi")
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	timeout = min(6*time.Hour, max(time.Second, timeout))
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	prompt := IterationPrompt(in)
	providerPrompt, err := p.compress(ctx, in, "pre_send", prompt)
	if err != nil {
		return Turn{}, err
	}
	result := Turn{Prompt: prompt}
	evidence := []string{"transport=pi-rpc", fmt.Sprintf("turnTimeoutMs=%d", timeout.Milliseconds())}
	failed := func(cause error) (Turn, error) {
		if cleanup := p.dispose(); cleanup != nil {
			return Turn{}, errors.Join(cause, cleanup)
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			result.Fields = map[string]any{"outcome": "stopped", "summary": "Turn aborted by operator stop signal; managed pi session is being closed.", "shouldStop": true, "failureClass": "stop-requested", "evidence": evidence}
		} else {
			result.Fields = map[string]any{"outcome": "infra-retry", "summary": cause.Error(), "shouldStop": false, "failureClass": "runtime-error", "nextAction": "Retry after backoff; the managed pi session will be rebuilt.", "evidence": evidence}
		}
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return failed(err)
	}
	if p.session == nil {
		session := transports.NewPi(transports.PiOptions{ResponseTimeout: timeout})
		// Turn cancellation is handled by Send/RunPromptFlow and dispose. Session
		// lifetime crosses successful turns, then Close joins its original owner.
		if err := session.StartInvocation(context.WithoutCancel(ctx), p.Invocation); err != nil {
			return failed(errors.Join(err, session.Close()))
		}
		p.session = session
	}
	reset, err := p.session.NewSession(ctx)
	if err != nil {
		return failed(err)
	}
	if reset["success"] != true {
		return failed(fmt.Errorf("pi RPC new_session rejected: %v", reset["error"]))
	}
	flow, err := p.session.RunPromptFlow(ctx, providerPrompt, nil, timeout)
	if err != nil {
		return failed(err)
	}
	raw := ""
	if flow.Text != nil {
		raw = fmt.Sprint(flow.Text)
	}
	result.Raw, err = p.compress(context.WithoutCancel(ctx), in, "post_receive", raw)
	if err != nil {
		return Turn{}, errors.Join(err, p.dispose())
	}
	result.Fields = ParseIteration(raw)
	if result.Fields == nil {
		result.Fields = map[string]any{"outcome": "infra-retry", "summary": "Provider output did not include a valid JSON payload for the iteration contract.", "shouldStop": false, "failureClass": "runtime-error", "nextAction": "Retry with stricter output formatting.", "evidence": evidence}
	}
	if result.Raw == raw {
		result.Raw = text16.TrimSpace(raw)
	}
	return result, nil
}
