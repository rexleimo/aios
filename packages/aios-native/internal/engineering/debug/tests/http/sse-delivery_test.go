package http_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	api "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/http"
)

type heldStream struct {
	orderedStream
	entered, release chan struct{}
	fail             bool
}

func (w *heldStream) Write(b []byte) (int, error) {
	close(w.entered)
	<-w.release
	if w.fail {
		return 0, errors.New("synthetic disconnected SSE")
	}
	return len(b), nil
}
func TestSSEDeliveryWaitReleases(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "runtime-close", true: "disconnected-write"}[fail], func(t *testing.T) {
			events := api.NewEventBus()
			subscribed := make(chan struct{})
			events.OnSubscribe = func() { close(subscribed) }
			w := &heldStream{orderedStream: orderedStream{headers: make(http.Header)}, entered: make(chan struct{}), release: make(chan struct{}), fail: fail}
			joined := make(chan struct{})
			go func() { defer close(joined); events.Serve(context.Background(), w) }()
			<-subscribed
			emitted := make(chan struct{})
			go func() { events.Emit(d.O(d.F("id", d.S("accepted")))); close(emitted) }()
			<-w.entered
			if fail {
				close(w.release)
			} else {
				events.Close()
			}
			select {
			case <-emitted:
			case <-time.After(time.Second):
				t.Fatal("SSE delivery wait retained disconnected/closing subscriber")
			}
			if !fail {
				close(w.release)
			}
			events.Close()
			<-joined
			if events.Subscribers() != 0 {
				t.Fatal("SSE subscriber retained")
			}
		})
	}
}
