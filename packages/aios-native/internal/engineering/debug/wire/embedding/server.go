// Package embedding is the bounded transport for legacy public Debug exports.
// Storage, dispatch, events and HTTP remain native; only caller values and
// caller-owned extension callbacks cross this private loopback channel.
package embedding

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
)

type peer struct {
	mu          sync.Mutex
	writeMu     sync.Mutex
	sequence    uint64
	token       string
	listener    net.Listener
	control     net.Conn
	connections map[net.Conn]bool
	callbacks   map[string]chan callbackResult
	stores      map[string]*storage.Store
	owners      map[string]string
	roots       map[string]d.Value
	buses       map[string]*eventBus
	apis        map[string]*apiServer
	emissions   map[string]*emission
	values      *values
	workers     sync.WaitGroup
	readers     sync.WaitGroup
	active      atomic.Int64
	background  atomic.Int64
	stop        chan struct{}
	stopOnce    sync.Once
	closing     bool
}

func newPeer(token string) *peer {
	return &peer{token: token, connections: map[net.Conn]bool{}, callbacks: map[string]chan callbackResult{}, stores: map[string]*storage.Store{}, owners: map[string]string{}, roots: map[string]d.Value{}, buses: map[string]*eventBus{}, apis: map[string]*apiServer{}, emissions: map[string]*emission{}, values: newValues(), stop: make(chan struct{})}
}
func (p *peer) id(kind string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sequence++
	return kind + strconv.FormatUint(p.sequence, 10)
}
func (p *peer) send(c net.Conn, v d.Value) error {
	b, e := j.Stringify(v, 0)
	if e != nil {
		return e
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, e = c.Write(append(b, '\n'))
	return e
}
func (p *peer) requestStop() {
	p.stopOnce.Do(func() {
		p.mu.Lock()
		p.closing = true
		p.control = nil
		for id, ch := range p.callbacks {
			ch <- callbackResult{err: errors.New("Native Debug owner closed")}
			delete(p.callbacks, id)
		}
		p.mu.Unlock()
		close(p.stop)
	})
}
func (p *peer) serve(c net.Conn) {
	defer p.readers.Done()
	defer func() {
		p.mu.Lock()
		delete(p.connections, c)
		isControl := p.control == c
		p.mu.Unlock()
		_ = c.Close()
		if isControl {
			p.requestStop()
		}
	}()
	reader := bufio.NewReader(c)
	for {
		line, e := reader.ReadBytes('\n')
		if e != nil {
			return
		}
		request, e := j.Parse(line)
		if e != nil || request.Get("token").Text != p.token {
			_ = p.send(c, d.O(d.F("error", d.Error("Invalid Debug transport capability"))))
			return
		}
		if request.Get("type").Text == "attach" {
			p.mu.Lock()
			if p.control != nil {
				p.mu.Unlock()
				return
			}
			p.control = c
			p.mu.Unlock()
			_ = p.send(c, d.O(d.F("type", d.S("attached"))))
			p.status()
			continue
		}
		if request.Get("type").Text == "callbackResult" {
			p.finishCallback(request)
			continue
		}
		p.mu.Lock()
		if p.closing {
			p.mu.Unlock()
			return
		}
		p.workers.Add(1)
		p.active.Add(1)
		p.mu.Unlock()
		go func(req d.Value) {
			defer p.workers.Done()
			defer func() { p.active.Add(-1); p.status() }()
			op := req.Get("op").Text
			var value d.Value
			var err error
			if op == "peer.shutdown" {
				value = d.U
			} else {
				value, err = d.Catch(func() d.Value { v, e := p.operation(op, req.Get("body")); d.Must(e); return v })
			}
			response := d.O(d.F("type", d.S("response")), d.F("id", req.Get("id")))
			if err != nil {
				response.Set("error", errorValue(err))
			} else {
				response.Set("value", p.values.encode(value))
			}
			_ = p.send(c, response)
			if op == "peer.shutdown" {
				p.requestStop()
			}
		}(request)
	}
}
func (p *peer) status() {
	p.mu.Lock()
	if p.control == nil {
		p.mu.Unlock()
		return
	}
	pending := 0
	retain := []d.Value{}
	keepAlive := false
	for id, s := range p.stores {
		n := s.Pending()
		pending += n
		if n > 0 {
			retain = append(retain, d.S(p.owners[id]))
		}
	}
	for _, a := range p.apis {
		if a.listening() {
			keepAlive = true
			retain = append(retain, d.S(a.owner), d.S(a.storeOwner), d.S(a.eventOwner))
		}
	}
	busy := p.active.Load() > 0 || p.background.Load() > 0 || pending > 0 || len(p.callbacks) > 0 || len(p.emissions) > 0
	c := p.control
	if !busy {
		p.values.clear()
	}
	_ = p.send(c, d.O(d.F("type", d.S("status")), d.F("busy", d.B(busy)), d.F("keepAlive", d.B(keepAlive || pending > 0 || p.background.Load() > 0)), d.F("retain", d.A(retain...))))
	p.mu.Unlock()
}
func (p *peer) close() error {
	_ = p.listener.Close()
	p.mu.Lock()
	p.closing = true
	apis := []*apiServer{}
	stores := []*storage.Store{}
	for _, a := range p.apis {
		apis = append(apis, a)
	}
	for _, s := range p.stores {
		stores = append(stores, s)
	}
	p.mu.Unlock()
	for _, a := range apis {
		_ = a.close()
	}
	p.workers.Wait()
	for _, s := range stores {
		_ = s.Close()
	}
	p.mu.Lock()
	for _, ch := range p.callbacks {
		ch <- callbackResult{err: errors.New("Native Debug peer closed")}
	}
	p.callbacks = map[string]chan callbackResult{}
	connections := []net.Conn{}
	for c := range p.connections {
		connections = append(connections, c)
	}
	p.mu.Unlock()
	for _, c := range connections {
		_ = c.Close()
	}
	p.readers.Wait()
	return nil
}
func Serve(ctx context.Context, token, rendezvous string, input io.ReadCloser) error {
	p := newPeer(token)
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	p.listener = listener
	ready := d.O(d.F("schemaVersion", d.N(1)), d.F("token", d.S(token)), d.F("address", d.S(listener.Addr().String())), d.F("pid", d.N(float64(os.Getpid()))))
	b, e := j.Stringify(ready, 0)
	if e != nil {
		_ = listener.Close()
		return e
	}
	if e = os.WriteFile(rendezvous, b, 0600); e != nil {
		_ = listener.Close()
		return e
	}
	ownerDone := make(chan struct{})
	go func() { defer close(ownerDone); _, _ = io.Copy(io.Discard, input); p.requestStop() }()
	acceptDone := make(chan struct{})
	go func() {
		defer close(acceptDone)
		for {
			c, e := listener.Accept()
			if e != nil {
				return
			}
			p.mu.Lock()
			p.connections[c] = true
			p.mu.Unlock()
			p.readers.Add(1)
			go p.serve(c)
		}
	}()
	select {
	case <-ctx.Done():
	case <-p.stop:
	}
	_ = input.Close()
	<-ownerDone
	_ = listener.Close()
	<-acceptDone
	return p.close()
}
func randomToken() string {
	var b [24]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(fmt.Errorf("Debug transport entropy: %w", e))
	}
	return hex.EncodeToString(b[:])
}
