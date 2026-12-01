package http_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	api "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/http"
)

type orderedStream struct {
	mu      sync.Mutex
	headers http.Header
	written atomic.Bool
	trace   *[]string
	traceMu *sync.Mutex
}

func (w *orderedStream) Header() http.Header { return w.headers }
func (w *orderedStream) WriteHeader(int)     {}
func (w *orderedStream) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.traceMu.Lock()
	*w.trace = append(*w.trace, "stream.Write: "+string(b))
	w.traceMu.Unlock()
	w.written.Store(true)
	return len(b), nil
}

type orderedReply struct {
	*httptest.ResponseRecorder
	stream *orderedStream
	t      *testing.T
}

func (w *orderedReply) Write(b []byte) (int, error) {
	w.stream.traceMu.Lock()
	*w.stream.trace = append(*w.stream.trace, "ingest.Write: "+string(b))
	w.stream.traceMu.Unlock()
	if !w.stream.written.Load() {
		w.t.Error("SSE-order contract: ingest reply written before subscribed stream frame; queue admission is not stream.Write")
	}
	return w.ResponseRecorder.Write(b)
}

func TestSSEStreamBeforeIngestReply(t *testing.T) {
	var trace []string
	var traceMu sync.Mutex
	events := api.NewEventBus()
	subscribed, release := make(chan struct{}), make(chan struct{})
	events.OnSubscribe = func() { close(subscribed); <-release }
	r := start(t, app.Config{Port: 0, Events: events})
	events.OnEmit = func(d.Value) { traceMu.Lock(); trace = append(trace, "EventBus.OnEmit"); traceMu.Unlock() }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &orderedStream{headers: make(http.Header), trace: &trace, traceMu: &traceMu}
	joined := make(chan struct{})
	go func() { defer close(joined); events.Serve(ctx, w) }()
	<-subscribed
	// Hold only subscriber scheduling. The independent timer guarantees fixture
	// progress; the positive assertion is the actual Write invocation order.
	timer := time.AfterFunc(100*time.Millisecond, func() { close(release) })
	defer timer.Stop()
	reply := &orderedReply{ResponseRecorder: httptest.NewRecorder(), stream: w, t: t}
	r.API.ServeHTTP(reply, httptest.NewRequest("POST", "/api/logs/single", strings.NewReader(`{"id":"ordered","timestamp":1,"level":"info","message":"frame-before-reply"}`)))
	<-release
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	for !w.written.Load() {
		select {
		case <-deadline.C:
			t.Fatal("queued frame never delivered")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	<-joined
	if reply.Code != 200 || reply.Body.String() != `{"success":true}` {
		t.Fatal(reply.Code, reply.Body.String())
	}
	traceMu.Lock()
	defer traceMu.Unlock()
	t.Logf("actual ordered IO trace: %q", trace)
}
