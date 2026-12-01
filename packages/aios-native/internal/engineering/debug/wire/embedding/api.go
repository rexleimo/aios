package embedding

import (
	"context"
	"fmt"
	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	api "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/http"
	"net"
	"net/http"
	"sync"
)

type apiServer struct {
	mu                                 sync.Mutex
	p                                  *peer
	owner, storeOwner, bus, eventOwner string
	sse                                *api.EventBus
	server                             *http.Server
	listener                           net.Listener
	serveDone, closeDone               chan struct{}
	port                               int
}

func (a *apiServer) listening() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.listener != nil }
func (a *apiServer) listen(port int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.listener != nil {
		return nil
	}
	if port < 0 || port > 65535 {
		return fmt.Errorf("options.port should be >= 0 and < 65536. Received type number (%d).", port)
	}
	l, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if e != nil {
		return e
	}
	a.listener = l
	a.port = l.Addr().(*net.TCPAddr).Port
	a.sse = api.NewEventBus()
	a.closeDone = nil
	handler := api.Handler{Store: publicStore{a.p, a.storeOwner}, Events: a, Asset: app.UI, Encode: a.p.serialize, Current: a.p.values.current}
	a.server = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != "/api/events" {
			a.p.mu.Lock()
			a.p.active.Add(1)
			a.p.mu.Unlock()
			defer func() { a.p.active.Add(-1); a.p.status() }()
		}
		handler.ServeHTTP(w, r)
	})}
	a.serveDone = make(chan struct{})
	server, done := a.server, a.serveDone
	go func() { defer close(done); _ = server.Serve(l) }()
	return nil
}
func (a *apiServer) address() d.Value {
	a.mu.Lock()
	defer a.mu.Unlock()
	port := 0
	if a.listener != nil {
		port = a.port
	}
	return d.O(d.F("port", d.N(float64(port))))
}
func (a *apiServer) close() error {
	a.mu.Lock()
	if a.closeDone != nil {
		done := a.closeDone
		a.mu.Unlock()
		<-done
		return nil
	}
	if a.listener == nil {
		a.mu.Unlock()
		return nil
	}
	a.closeDone = make(chan struct{})
	done := a.closeDone
	server, l, sse, served := a.server, a.listener, a.sse, a.serveDone
	a.listener = nil
	a.mu.Unlock()
	sse.Close()
	e := server.Shutdown(context.Background())
	_ = l.Close()
	<-served
	close(done)
	return e
}
func (a *apiServer) broadcast(raw string) {
	a.mu.Lock()
	sse := a.sse
	a.mu.Unlock()
	sse.Broadcast(raw)
}
func (a *apiServer) Serve(ctx context.Context, w http.ResponseWriter) {
	a.mu.Lock()
	sse := a.sse
	a.mu.Unlock()
	sse.Serve(ctx, w)
}
func (a *apiServer) Emit(v d.Value) {
	if a.bus != "" {
		a.p.emitNative(a.bus, v)
		return
	}
	_, e := a.p.callback(d.O(d.F("action", d.S("event-emit")), d.F("owner", d.S(a.eventOwner)), d.F("value", a.p.values.encode(v))))
	d.Must(e)
}
