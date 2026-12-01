package wire_test

import (
	"context"
	"errors"
	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/wire"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type barrierFiles struct {
	storage.OSFiles
	entered  chan int
	releases []chan struct{}
	mu       sync.Mutex
	next     int
	fail     bool
}

func (f *barrierFiles) Append(p string, b []byte) error {
	f.mu.Lock()
	i := f.next
	f.next++
	f.mu.Unlock()
	f.entered <- i
	<-f.releases[i]
	if f.fail {
		return errors.New("synthetic append failure")
	}
	return f.OSFiles.Append(p, b)
}

type output struct {
	mu     sync.Mutex
	frames []j.Value
	notify chan struct{}
}

func (o *output) Write(b []byte) (int, error) {
	v, e := j.Parse(b)
	if e != nil {
		return 0, e
	}
	o.mu.Lock()
	o.frames = append(o.frames, v)
	o.mu.Unlock()
	select {
	case o.notify <- struct{}{}:
	default:
	}
	return len(b), nil
}
func (o *output) wait(t *testing.T, id string) j.Value {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		o.mu.Lock()
		for _, v := range o.frames {
			if v.Get("id").JSString() == id {
				o.mu.Unlock()
				return v
			}
		}
		o.mu.Unlock()
		select {
		case <-o.notify:
		case <-deadline.C:
			t.Fatal("missing response " + id)
		}
	}
}
func TestWireCancellation(t *testing.T) {
	t.Run("WIRE-cancel", func(t *testing.T) {
		for _, fail := range []bool{false, true} {
			t.Run(map[bool]string{false: "accepted-write", true: "late-throw"}[fail], func(t *testing.T) {
				f := &barrierFiles{entered: make(chan int, 2), releases: []chan struct{}{make(chan struct{})}, fail: fail}
				s := storage.New(storage.Config{DataDir: filepath.Join(t.TempDir(), "data"), Files: f})
				h := wire.Handler{Store: s}
				in, writer := io.Pipe()
				out := &output{notify: make(chan struct{}, 16)}
				done := make(chan error, 1)
				go func() {
					done <- wire.Serve(context.Background(), in, out, wire.Config{Handler: h.Call, Tools: app.Tools()})
				}()
				_, _ = io.WriteString(writer, "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"debug_hub.record_event\",\"arguments\":{\"message\":\"accepted\"}}}\n")
				<-f.entered
				_, _ = io.WriteString(writer, "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/cancelled\",\"params\":{\"requestId\":1}}\n{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"ping\"}\n")
				out.wait(t, "2")
				close(f.releases[0])
				_ = writer.Close()
				if e := <-done; e != nil {
					t.Fatal(e)
				}
				_ = s.Close()
				out.mu.Lock()
				defer out.mu.Unlock()
				for _, v := range out.frames {
					if v.Get("id").JSString() == "1" {
						t.Fatal("late cancelled response")
					}
				}
				events, e := s.ReadEvents(d.U)
				if e != nil {
					t.Fatal(e)
				}
				want := 1
				if fail {
					want = 0
				}
				if len(events.Items) != want {
					t.Fatal("accepted effect lost")
				}
			})
		}
		t.Run("reused-id-finalizer", func(t *testing.T) {
			f := &barrierFiles{entered: make(chan int, 2), releases: []chan struct{}{make(chan struct{}), make(chan struct{})}}
			s := storage.New(storage.Config{DataDir: filepath.Join(t.TempDir(), "data"), Files: f})
			h := wire.Handler{Store: s}
			in, writer := io.Pipe()
			out := &output{notify: make(chan struct{}, 16)}
			done := make(chan error, 1)
			go func() {
				done <- wire.Serve(context.Background(), in, out, wire.Config{Handler: h.Call, Tools: app.Tools()})
			}()
			request := "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"debug_hub.record_event\",\"arguments\":{\"message\":\"accepted\"}}}\n"
			_, _ = io.WriteString(writer, request)
			<-f.entered
			_, _ = io.WriteString(writer, request)
			<-f.entered
			close(f.releases[0])
			out.wait(t, "1")
			_, _ = io.WriteString(writer, "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/cancelled\",\"params\":{\"requestId\":1}}\n{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"ping\"}\n")
			out.wait(t, "2")
			close(f.releases[1])
			_ = writer.Close()
			if e := <-done; e != nil {
				t.Fatal(e)
			}
			_ = s.Close()
			count := 0
			for _, v := range out.frames {
				if v.Get("id").JSString() == "1" {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("reused ID controller lost: %d replies", count)
			}
			events, _ := s.ReadEvents(d.U)
			if len(events.Items) != 2 {
				t.Fatal("accepted effects must both complete")
			}
		})
	})
}
