package team

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	teamdomain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"sync"
)

const callbackProtocol = "aios.collaboration.callback.v1"

type callbackReply struct {
	Protocol string          `json:"protocol"`
	Type     string          `json:"type"`
	ID       uint64          `json:"id"`
	Result   json.RawMessage `json:"result"`
	Error    string          `json:"error"`
}
type callbackResult struct {
	value any
	err   error
}
type callbackRelay struct {
	ctx        context.Context
	output     *json.Encoder
	writeMu    sync.Mutex
	mu         sync.Mutex
	next       uint64
	pending    map[uint64]chan callbackReply
	registered map[string]bool
}

func (r *callbackRelay) write(value any) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	raw, err := p.MarshalJSONValue(value)
	if err != nil {
		return err
	}
	return r.output.Encode(json.RawMessage(raw))
}
func (r *callbackRelay) call(ctx context.Context, kind string, input any, out any) error {
	if !r.registered[kind] {
		return fmt.Errorf("callback kind not registered: %s", kind)
	}
	r.mu.Lock()
	r.next++
	id := r.next
	reply := make(chan callbackReply, 1)
	r.pending[id] = reply
	r.mu.Unlock()
	defer func() { r.mu.Lock(); delete(r.pending, id); r.mu.Unlock() }()
	if err := r.write(map[string]any{"protocol": callbackProtocol, "type": "call", "id": id, "kind": kind, "inputs": input}); err != nil {
		return err
	}
	select {
	case result := <-reply:
		if result.Error != "" {
			return errors.New(result.Error)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(result.Result, out)
	case <-ctx.Done():
		return ctx.Err()
	case <-r.ctx.Done():
		return r.ctx.Err()
	}
}

// callbackSDK keeps the only input reader on this stack. The caller acknowledges
// callbacks-finished with end; only after that barrier can a final result publish.
func callbackSDK(parent context.Context, op string, input json.RawMessage, kinds []string, decoder *json.Decoder, output *json.Encoder, app teamdomain.Application) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	r := &callbackRelay{ctx: ctx, output: output, pending: map[uint64]chan callbackReply{}, registered: map[string]bool{}}
	for _, kind := range kinds {
		switch kind {
		case "phase", "snapshot", "speaker", "harness", "enforcer", "status":
		default:
			return fmt.Errorf("unsupported collaboration callback kind: %s", kind)
		}
		if r.registered[kind] {
			return fmt.Errorf("duplicate collaboration callback kind: %s", kind)
		}
		r.registered[kind] = true
	}
	complete := make(chan callbackResult, 1)
	finished := make(chan struct{})
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		result := callbackResult{}
		defer func() {
			if problem := recover(); problem != nil {
				result.err = fmt.Errorf("callback operation panic: %v", problem)
			}
			complete <- result
			close(finished)
			_ = r.write(map[string]any{"protocol": callbackProtocol, "type": "callbacks-finished"})
		}()
		result.value, result.err = callbackOperation(ctx, r, op, input, app)
	}()
	var transportError error
	for {
		var reply callbackReply
		if err := decoder.Decode(&reply); err != nil {
			transportError = fmt.Errorf("collaboration callback host closed: %w", err)
			break
		}
		if reply.Protocol != callbackProtocol {
			transportError = fmt.Errorf("invalid collaboration callback protocol")
			break
		}
		if reply.Type == "end" {
			select {
			case <-finished:
			default:
				transportError = fmt.Errorf("callback host ended before operation settled")
			}
			break
		}
		if reply.Type != "reply" {
			transportError = fmt.Errorf("unsupported callback message type: %s", reply.Type)
			break
		}
		r.mu.Lock()
		waiter, ok := r.pending[reply.ID]
		if ok {
			delete(r.pending, reply.ID)
		}
		r.mu.Unlock()
		if !ok {
			transportError = fmt.Errorf("unknown or consumed callback id: %d", reply.ID)
			break
		}
		waiter <- reply
	}
	if transportError != nil {
		cancel()
	}
	result := <-complete
	<-joined
	if transportError != nil {
		return errors.Join(transportError, result.err)
	}
	if err := parent.Err(); err != nil {
		return err
	}
	envelope := map[string]any{"protocol": callbackProtocol, "type": "result", "result": result.value}
	if result.err != nil {
		envelope["error"] = result.err.Error()
	}
	if err := r.write(envelope); err != nil {
		return errors.Join(result.err, err)
	}
	return result.err
}
