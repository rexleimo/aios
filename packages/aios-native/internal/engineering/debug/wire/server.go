// Package wire implements debug-hub's SDK-1.29 stdio profile.
package wire

import (
	"context"
	"fmt"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"io"
	"sync"
	"sync/atomic"
)

type Config struct {
	Handler func(context.Context, string, d.Value) (d.Value, error)
	Tools   d.Value
	OnError func(error)
}
type cancellation struct{ cancelled atomic.Bool }

func Serve(ctx context.Context, input io.ReadCloser, output io.Writer, c Config) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var mu sync.Mutex
	var writing sync.Mutex
	var workers sync.WaitGroup
	inflight := map[string]*cancellation{}
	var writeError error
	send := func(id, result, errValue d.Value, flag *cancellation) {
		writing.Lock()
		defer writing.Unlock()
		if flag != nil && flag.cancelled.Load() {
			return
		}
		if writeError != nil {
			return
		}
		value := d.O(d.F("result", result), d.F("jsonrpc", d.S("2.0")), d.F("id", id))
		if errValue.Kind != j.Undefined {
			value = d.O(d.F("jsonrpc", d.S("2.0")), d.F("id", id), d.F("error", errValue))
		}
		b, e := j.Stringify(value, 0)
		if e == nil {
			_, e = output.Write(append(b, '\n'))
		}
		if e != nil {
			writeError = e
			stop()
			_ = input.Close()
		}
	}
	inputDone := make(chan struct{})
	readerJoined := make(chan struct{})
	go func() {
		defer close(readerJoined)
		select {
		case <-ctx.Done():
			_ = input.Close()
		case <-inputDone:
		}
	}()
	err := Frames(input, func(line []byte) {
		request, e := j.Parse(line)
		if e != nil || !validEnvelope(request) {
			if c.OnError != nil {
				c.OnError(fmt.Errorf("Invalid JSON-RPC message"))
			}
			return
		}
		id := request.Get("id")
		method := request.Get("method").Text
		if id.Kind == j.Undefined {
			if method == "notifications/cancelled" && len(validate(schemas.Get("CancelledNotificationSchema"), request, nil)) == 0 {
				target := request.Get("params").Get("requestId")
				mu.Lock()
				if p := inflight[idKey(target)]; p != nil {
					p.cancelled.Store(true)
				}
				mu.Unlock()
			}
			return
		}
		if method != "initialize" && method != "ping" && method != "tools/list" && method != "tools/call" {
			send(id, d.U, rpcError(-32601, "Method not found"), nil)
			return
		}
		flag := &cancellation{}
		mu.Lock()
		inflight[idKey(id)] = flag
		mu.Unlock()
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() {
				mu.Lock()
				if inflight[idKey(id)] == flag {
					delete(inflight, idKey(id))
				}
				mu.Unlock()
			}()
			if method != "initialize" && method != "ping" && method != "tools/list" && method != "tools/call" {
				send(id, d.U, rpcError(-32601, "Method not found"), flag)
				return
			}
			if request.Get("params").Get("task").Truthy() && len(validate(schemas.Get("TaskAugmentedRequestParamsSchema"), request.Get("params"), nil)) == 0 {
				send(id, d.U, rpcError(-32603, "Server does not support task creation (required for "+method+")"), flag)
				return
			}
			if message := validation(request); message != "" {
				send(id, d.U, rpcError(-32603, message), flag)
				return
			}
			p := request.Get("params")
			var result d.Value
			switch method {
			case "initialize":
				version := p.Get("protocolVersion").Text
				supported := false
				for _, s := range []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05", "2024-10-07"} {
					if s == version {
						supported = true
					}
				}
				if !supported {
					version = "2025-11-25"
				}
				result = d.O(d.F("protocolVersion", d.S(version)), d.F("capabilities", d.O(d.F("tools", d.O()))), d.F("serverInfo", d.O(d.F("name", d.S("debug-hub")), d.F("version", d.S("0.3.0")))))
			case "ping":
				result = d.O()
			case "tools/list":
				result = d.O(d.F("tools", c.Tools))
			case "tools/call":
				value, e := c.Handler(context.WithoutCancel(ctx), p.Get("name").Text, d.Coalesce(p.Get("arguments"), d.O()))
				result = d.O()
				if e != nil {
					value = d.Error(e.Error())
				}
				b, encodeError := j.Stringify(value, 0)
				if encodeError != nil {
					b, _ = j.Stringify(d.Error(encodeError.Error()), 0)
					e = encodeError
				}
				result.Set("content", d.A(d.O(d.F("type", d.S("text")), d.F("text", d.S(string(b))))))
				if e != nil {
					result.Set("isError", d.B(true))
				}
			}
			send(id, result, d.U, flag)
		}()
	}, c.OnError)
	close(inputDone)
	<-readerJoined
	workers.Wait()
	writing.Lock()
	defer writing.Unlock()
	if writeError != nil {
		return writeError
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
func rpcError(code float64, message string) d.Value {
	return d.O(d.F("code", d.N(code)), d.F("message", d.S(message)))
}
func idKey(v d.Value) string { return fmt.Sprint(v.Kind) + ":" + v.JSString() }
