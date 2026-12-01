package proxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/jsonrpc"
)

type requestID = jsonrpc.ID

type pendingRequests struct {
	mu     sync.Mutex
	values map[requestID][]byte
}

func (p *pendingRequests) add(id requestID, request []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, exists := p.values[id]; exists {
		return errors.New("duplicate pending client request ID")
	}
	p.values[id] = request
	return nil
}

func (p *pendingRequests) take(id requestID) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	request := p.values[id]
	delete(p.values, id)
	return request
}

func (p *pendingRequests) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.values)
}

// Decoding only the envelope leaves original field order and raw values intact.
func envelope(line []byte) (requestID, bool, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(line, &fields) != nil {
		return requestID{}, false, false
	}
	id, hasID := jsonrpc.ParseID(fields["id"])
	_, hasMethod := fields["method"]
	return id, hasID, hasMethod
}

const parseError = `{"jsonrpc":"2.0","error":{"code":-32700,"message":"Parse error"},"id":null}`

func (r *relay) readClient(output io.Writer) error {
	writer := &lineWriter{writer: output}
	return eachLine(r.config.Input, func(line []byte) error {
		if !json.Valid(line) {
			return r.output.line([]byte(parseError))
		}
		line, err := r.normalize(line)
		if err != nil {
			return err
		}
		id, hasID, hasMethod := envelope(line)
		if hasID && hasMethod {
			if err := r.pending.add(id, line); err != nil {
				return err
			}
		}
		return writer.line(line)
	})
}

func (r *relay) readUpstream(input io.Reader) error {
	return eachLine(input, func(line []byte) error {
		if !json.Valid(line) {
			_, err := fmt.Fprintf(r.errors, "[aios-mcp-proxy] invalid upstream JSON: %s\n", line)
			return err
		}
		line, err := r.normalize(line)
		if err != nil {
			return err
		}
		id, hasID, hasMethod := envelope(line)
		if hasID && !hasMethod {
			if request := r.pending.take(id); request != nil && r.config.Transform != nil {
				r.tasks.Add(1)
				go func() {
					defer r.tasks.Done()
					response, err := r.transform(request, line)
					if err == nil {
						err = r.output.line(response)
					}
					if err != nil {
						r.fail(fmt.Errorf("transform response: %w", err))
					}
				}()
				return nil
			}
		}
		return r.output.line(line)
	})
}

func (r *relay) normalize(line []byte) (out []byte, err error) {
	if r.config.Normalize == nil {
		return line, nil
	}
	defer callbackPanic(&err)
	out, err = r.config.Normalize(line)
	if err == nil && !json.Valid(out) {
		err = errors.New("normalizer returned invalid JSON")
	}
	return out, err
}

func (r *relay) transform(request, response []byte) (out []byte, err error) {
	defer callbackPanic(&err)
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	out, err = r.config.Transform(r.ctx, request, response)
	if err == nil {
		err = r.ctx.Err()
	}
	if err == nil && !json.Valid(out) {
		err = errors.New("transform returned invalid JSON")
	}
	return out, err
}

func callbackPanic(err *error) {
	if value := recover(); value != nil {
		*err = fmt.Errorf("callback panic: %v", value)
	}
}
