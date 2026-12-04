package transports

import (
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"math"
	"reflect"
	"sync"
	"time"
)

type Record = map[string]any
type reply struct {
	record Record
	err    error
}
type Approver func(context.Context, Record) (Record, error)
type PiOptions struct {
	ResponseTimeout time.Duration
	Approver        Approver
	Event           func(Record)
	ParseError      func([]byte, error)
}
type PiSession struct {
	mu                sync.Mutex
	writeMu           sync.Mutex
	pending           map[string]chan reply
	settled           map[uint64]chan error
	counter           uint64
	settledCounter    uint64
	writer            io.WriteCloser
	run               *clients.Session
	ctx               context.Context
	cancel            context.CancelFunc
	done              chan struct{}
	closing           chan struct{}
	options           PiOptions
	closed, started   bool
	proof             process.Termination
	waitErr           error
	startErr          error
	callbacks         sync.WaitGroup
	requests          sync.WaitGroup
	closeOnce         sync.Once
	closeDone         chan struct{}
	closeErr          error
	transportCloseErr error
}

func NewPi(options PiOptions) *PiSession {
	if options.ResponseTimeout <= 0 {
		options.ResponseTimeout = time.Minute
	}
	return &PiSession{pending: map[string]chan reply{}, settled: map[uint64]chan error{}, options: options, closing: make(chan struct{}), closeDone: make(chan struct{})}
}
func (s *PiSession) Start(ctx context.Context, spec process.Spec) error {
	if len(spec.Input) != 0 || spec.WindowsCommandLine != "" {
		return errors.New("pi RPC requires an argv invocation and streaming session input")
	}
	return s.StartInvocation(ctx, clients.Invocation{Command: spec.Path, Args: spec.Args, Caller: turn.LaunchContext{CWD: spec.Cwd, Env: spec.Env}})
}

type sessionInput struct{ session *clients.Session }

func (w sessionInput) Write(raw []byte) (int, error) { return w.session.Write(raw) }
func (w sessionInput) Close() error                  { return w.session.CloseInput() }

// StartInvocation keeps Pi business framing above Execution's original duplex
// owner. No Pi code starts a second process or reconstructs a process identity.
func (s *PiSession) StartInvocation(ctx context.Context, invocation clients.Invocation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.closed {
		return errors.New("pi RPC session already started")
	}
	s.started = true
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.done = make(chan struct{})
	framer := &Framer{Record: s.handle, ParseError: s.options.ParseError}
	run, err := (clients.NativeProcess{}).OpenSession(s.ctx, invocation)
	if err != nil {
		s.closed = true
		s.startErr = err
		s.cancel()
		close(s.done)
		return err
	}
	s.run = run
	s.writer = sessionInput{run}
	go func() {
		_, readErr := io.Copy(framer, run)
		framer.Flush()
		proof, waitErr := run.Wait()
		s.mu.Lock()
		s.proof = proof
		if s.closed && errors.Is(readErr, io.ErrClosedPipe) {
			readErr = nil // Local close interrupts Read; raw Execution status remains.
		}
		s.waitErr = errors.Join(readErr, waitErr)
		closed := s.closed
		s.mu.Unlock()
		if !closed {
			s.fail(fmt.Errorf("pi RPC process closed (code %d)", proof.ChildExit))
		}
		close(s.done)
	}()
	return nil
}
func (s *PiSession) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started && !s.closed && s.run != nil
}
func (s *PiSession) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, ch := range s.pending {
		ch <- reply{err: err}
		delete(s.pending, id)
	}
	for id, ch := range s.settled {
		ch <- err
		delete(s.settled, id)
	}
}
func (s *PiSession) write(record Record) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	writer, closed := s.writer, s.closed
	s.mu.Unlock()
	if writer == nil || closed {
		return errors.New("pi RPC session is not running")
	}
	raw, err := p.MarshalJSONValue(record)
	if err != nil {
		return err
	}
	_, err = writer.Write(append(raw, '\n'))
	return err
}
func key(id any) string {
	if id != nil {
		switch reflect.TypeOf(id).Kind() {
		case reflect.Map, reflect.Slice, reflect.Array, reflect.Struct, reflect.Pointer, reflect.Func, reflect.Chan:
			return ""
		}
	}
	if n, ok := id.(float64); ok && (math.IsNaN(n) || math.IsInf(n, 0)) {
		return ""
	}
	raw, _ := p.MarshalJSONValue(id)
	return string(raw)
}
func (s *PiSession) handle(record Record) {
	if record == nil {
		return
	}
	kind, _ := record["type"].(string)
	if kind == "response" {
		s.mu.Lock()
		ch := s.pending[key(record["id"])]
		if ch != nil {
			delete(s.pending, key(record["id"]))
		}
		s.mu.Unlock()
		if ch != nil {
			ch <- reply{record: record}
		}
		return
	}
	if kind == "extension_ui_request" {
		method, _ := record["method"].(string)
		switch method {
		case "notify", "setStatus", "setWidget", "setTitle", "set_editor_text":
			return
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return
		}
		s.callbacks.Add(1)
		s.mu.Unlock()
		go func() {
			defer s.callbacks.Done()
			payload := Record{"cancelled": true}
			if s.options.Approver != nil {
				func() {
					defer func() { _ = recover() }()
					approved, err := s.options.Approver(s.ctx, record)
					if err == nil && approved != nil {
						payload = approved
					}
				}()
			}
			answer := Record{"type": "extension_ui_response", "id": record["id"]}
			for k, v := range payload {
				answer[k] = v
			}
			_ = s.write(answer)
		}()
		return
	}
	if kind == "agent_settled" {
		s.mu.Lock()
		for id, ch := range s.settled {
			ch <- nil
			delete(s.settled, id)
		}
		s.mu.Unlock()
	}
	if s.options.Event != nil {
		func() { defer func() { _ = recover() }(); s.options.Event(record) }()
	}
}
func (s *PiSession) Send(ctx context.Context, command Record) (Record, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errors.New("pi RPC session is not running")
	}
	s.requests.Add(1)
	defer s.requests.Done()
	payload := Record{}
	for k, v := range command {
		payload[k] = v
	}
	if _, ok := payload["id"]; !ok {
		s.counter++
		payload["id"] = fmt.Sprintf("aios-%d", s.counter)
	}
	ch := make(chan reply, 1)
	id := key(payload["id"])
	if id == "" {
		id = fmt.Sprintf("nonprimitive:%p", ch)
	}
	s.pending[id] = ch
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.pending[id] == ch {
			delete(s.pending, id)
		}
		s.mu.Unlock()
	}()
	if err := s.write(payload); err != nil {
		return nil, err
	}
	timer := time.NewTimer(s.options.ResponseTimeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		return r.record, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.closing:
		return nil, errors.New("pi RPC session closed by client")
	case <-timer.C:
		return nil, fmt.Errorf("pi RPC response timeout: %v (id %v)", payload["type"], payload["id"])
	}
}
func (s *PiSession) WaitSettled(ctx context.Context, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ch := make(chan error, 1)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("pi RPC session closed by client")
	}
	s.requests.Add(1)
	defer s.requests.Done()
	s.settledCounter++
	id := s.settledCounter
	s.settled[id] = ch
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.settled, id); s.mu.Unlock() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-s.closing:
		return errors.New("pi RPC session closed by client")
	case <-timer.C:
		return errors.New("pi RPC settled timeout")
	}
}
func (s *PiSession) Close() error {
	s.closeOnce.Do(func() { s.closeErr = s.close(); close(s.closeDone) })
	<-s.closeDone
	return s.closeErr
}

func (s *PiSession) close() error {
	s.mu.Lock()
	s.closed = true
	select {
	case <-s.closing:
	default:
		close(s.closing)
	}
	ctx, cancel, writer, run, done, startErr := s.ctx, s.cancel, s.writer, s.run, s.done, s.startErr
	s.mu.Unlock()
	s.fail(errors.New("pi RPC session closed by client"))
	cancelledByClose := cancel != nil && ctx.Err() == nil
	if cancel != nil {
		cancel()
	}
	if writer != nil {
		_ = writer.Close()
	}
	if run != nil {
		s.transportCloseErr = run.Close()
		<-done
	}
	// 中文注释：closed 在同一把锁下封住 Add；fail/关写端后等请求方法退栈，
	// 不能把唤醒 channel 当作 waiter 已经退出。OS descendants 仍由共享 run join。
	s.requests.Wait()
	s.callbacks.Wait()
	if run == nil {
		return startErr
	}
	s.mu.Lock()
	proof := s.proof
	s.mu.Unlock()
	cleanState := proof.State == "exited-clean" || proof.State == "cancelled-clean" || proof.State == "timed-out-clean"
	if !cleanState || proof.CleanupError != nil || !proof.OwnedTreeGone || !proof.ReadersJoined || !proof.InputJoined {
		return fmt.Errorf("pi RPC owned cleanup unproven: %s", proof.State)
	}
	// Wait and TransportCloseError retain the original work error. Close can
	// ignore its own cancellation once all owned resources are joined.
	return piDisposalError(s.transportCloseErr, cancelledByClose && proof.State == "cancelled-clean")
}
