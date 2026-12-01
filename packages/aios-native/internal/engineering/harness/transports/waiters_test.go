package transports

import (
	"bufio"
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("TEAM_PI_BUSINESS_FIXTURE") == "1" {
		piBusinessFixture()
		return
	}
	os.Exit(m.Run())
}
func TestCloseRejectsFailedStartWithoutProof(t *testing.T) {
	session := NewPi(PiOptions{})
	err := session.Start(context.Background(), process.Spec{Path: filepath.Join(t.TempDir(), "missing-owned-fixture")})
	if err == nil {
		t.Fatal("missing fixture unexpectedly started")
	}
	if err = session.Close(); err == nil {
		t.Fatal("startup error without typed termination proof admitted as clean")
	}
}

// Method/writer fixture only. Actual owned process and descendant admission
// remains with unchanged shared-core fixtures on each OS.
func TestCloseJoinsOutstandingRequestWriter(t *testing.T) {
	session := NewPi(PiOptions{})
	reader, writer := io.Pipe()
	defer reader.Close()
	session.writer = writer
	session.writeMu.Lock()
	locked := true
	defer func() {
		if locked {
			session.writeMu.Unlock()
		}
	}()
	requestReturned := make(chan error, 1)
	go func() {
		_, err := session.Send(context.Background(), Record{"type": "get_state"})
		requestReturned <- err
	}()
	deadline := time.Now().Add(time.Second)
	for {
		session.mu.Lock()
		registered := len(session.pending) > 0
		session.mu.Unlock()
		if registered {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("request never registered")
		}
		runtime.Gosched()
	}
	closeReturned := make(chan error, 1)
	go func() { closeReturned <- session.Close() }()
	for {
		session.mu.Lock()
		closing := session.closed
		session.mu.Unlock()
		if closing {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("close never started")
		}
		runtime.Gosched()
	}
	select {
	case err := <-closeReturned:
		t.Fatalf("close returned while owned method writer was blocked: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	session.writeMu.Unlock()
	locked = false
	select {
	case err := <-closeReturned:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("close failed to join method")
	}
	select {
	case err := <-requestReturned:
		if err == nil {
			t.Fatal("closed request succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("request waiter survived close")
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if len(session.pending) != 0 {
		t.Fatal("request registry survived close")
	}
}
func TestCloseSettlesOverwrittenRequestID(t *testing.T) {
	session := NewPi(PiOptions{ResponseTimeout: time.Hour})
	reader, writer := io.Pipe()
	defer reader.Close()
	session.writer = writer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	requests := make(chan error, 2)
	written := make(chan struct{}, 2)
	go func() {
		scanner := bufio.NewScanner(reader)
		for scanner.Scan() {
			written <- struct{}{}
		}
	}()
	for n := 0; n < 2; n++ {
		go func() {
			_, err := session.Send(ctx, Record{"type": "get_state", "id": "same-fixture-id"})
			requests <- err
		}()
		select {
		case <-written:
		case <-time.After(time.Second):
			t.Fatal("fixture write did not reach protocol reader")
		}
	}
	done := make(chan error, 1)
	go func() { done <- session.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(100 * time.Millisecond):
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("close did not settle after rescue cancellation")
		}
		t.Fatal("overwritten waiter survived close until caller rescue cancellation")
	}
	for n := 0; n < 2; n++ {
		select {
		case err := <-requests:
			if err == nil {
				t.Fatal("closed duplicate request succeeded")
			}
		case <-time.After(time.Second):
			t.Fatal("request did not exit")
		}
	}
}
