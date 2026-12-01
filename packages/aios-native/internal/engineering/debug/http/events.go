package http

import (
	"context"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"net/http"
	"sync"
)

type frame struct {
	raw  string
	done chan struct{}
}
type subscription struct {
	mu     sync.Mutex
	queue  []frame
	wake   chan struct{}
	closed chan struct{}
}

// EventBus is per-runtime. Listener failures never change an admitted append.
type EventBus struct {
	mu          sync.Mutex
	clients     map[*subscription]bool
	closed      chan struct{}
	once        sync.Once
	OnSubscribe func()
	OnEmit      func(j.Value)
}

func NewEventBus() *EventBus {
	return &EventBus{clients: map[*subscription]bool{}, closed: make(chan struct{})}
}
func (b *EventBus) Emit(v j.Value) {
	defer func() { _ = recover() }()
	raw, e := j.Stringify(v, 0)
	if e != nil {
		return
	}
	b.Broadcast(string(raw))
	if b.OnEmit != nil {
		b.OnEmit(v)
	}
}
func (b *EventBus) Broadcast(raw string) {
	raw = "data: " + raw + "\n\n"
	type delivery struct{ done, disconnected <-chan struct{} }
	pending := []delivery{}
	b.mu.Lock()
	for c := range b.clients {
		item := frame{raw: raw, done: make(chan struct{})}
		c.mu.Lock()
		c.queue = append(c.queue, item)
		c.mu.Unlock()
		pending = append(pending, delivery{item.done, c.closed})
		select {
		case c.wake <- struct{}{}:
		default:
		}
	}
	b.mu.Unlock()
	// Source EventBus emits synchronously: each subscribed response.write is
	// handled before the HTTP ingest reply. Never hold bus locks across IO.
	for _, item := range pending {
		select {
		case <-item.done:
		case <-item.disconnected:
		case <-b.closed:
		}
	}
}
func (b *EventBus) Close()           { b.once.Do(func() { close(b.closed) }) }
func (b *EventBus) Subscribers() int { b.mu.Lock(); defer b.mu.Unlock(); return len(b.clients) }
func (b *EventBus) Serve(ctx context.Context, w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(200)
	c := &subscription{wake: make(chan struct{}, 1), closed: make(chan struct{})}
	b.mu.Lock()
	b.clients[c] = true
	b.mu.Unlock()
	defer func() { b.mu.Lock(); delete(b.clients, c); b.mu.Unlock(); close(c.closed) }()
	if b.OnSubscribe != nil {
		b.OnSubscribe()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-b.closed:
			return
		case <-c.wake:
			c.mu.Lock()
			queue := c.queue
			c.queue = nil
			c.mu.Unlock()
			for _, item := range queue {
				if _, e := w.Write([]byte(item.raw)); e != nil {
					return
				}
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				close(item.done)
			}
		}
	}
}
