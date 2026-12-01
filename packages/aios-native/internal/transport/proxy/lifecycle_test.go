package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestUpstreamExitAndEOFDoNotWaitForClient(t *testing.T) {
	for _, mode := range []string{"exit", "stdout-eof", "pending-exit"} {
		t.Run(mode, func(t *testing.T) {
			s := newSession(t, Config{Spec: fixtureSpec(mode)})
			if mode == "pending-exit" {
				s.send(t, "{\"id\":1,\"method\":\"hold\"}\n")
			}
			start := time.Now()
			select {
			case err := <-s.done:
				if err == nil {
					t.Fatal("failed upstream reported success")
				}
				if mode == "exit" && !strings.Contains(s.stderr.buf.String(), "upstream diagnostic\x00\n") {
					t.Fatalf("upstream stderr not preserved: %q", s.stderr.buf.String())
				}
			case <-time.After(2 * time.Second):
				t.Fatal("upstream termination waited for client EOF")
			}
			if time.Since(start) > 2*time.Second {
				t.Fatal("upstream shutdown exceeded bound")
			}
			if _, err := io.WriteString(s.input, "after exit"); err == nil {
				t.Fatal("client input pump remained open")
			}
		})
	}
}

func TestClientEOFHasBoundedGrace(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("wait")})
	start := time.Now()
	if err := s.finish(t); err == nil || !strings.Contains(err.Error(), "EOF grace") {
		t.Fatalf("uncooperative upstream result: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("client EOF cleanup exceeded two seconds")
	}
}

func TestEOFDoesNotWaitForNoncooperativeTransform(t *testing.T) {
	started, release, exited := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	s := newSession(t, Config{Spec: fixtureSpec("echo"), Transform: func(_ context.Context, _, response []byte) ([]byte, error) {
		close(started)
		<-release
		defer close(exited)
		return response, nil
	}})
	s.send(t, "{\"id\":1,\"method\":\"ping\"}\n")
	<-started
	start := time.Now()
	if err := s.finish(t); err == nil || !strings.Contains(err.Error(), "EOF grace") {
		t.Fatalf("slow callback result: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("callback blocked EOF shutdown")
	}
	unblock()
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("released callback remained blocked")
	}
	if line, err := s.output.ReadBytes('\n'); len(line) != 0 || err != io.EOF {
		t.Fatalf("callback wrote after shutdown: %q %v", line, err)
	}
}

func TestDuplicateIDsFailExplicitly(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("echo")})
	s.send(t, "{\"id\":1e0,\"method\":\"hold\"}\n{\"id\":1,\"method\":\"hold\"}\n")
	if err := s.finish(t); err == nil || !strings.Contains(err.Error(), "duplicate pending") {
		t.Fatalf("duplicate ID was not rejected: %v", err)
	}
}

func TestTransformFailuresCloseWithDiagnostics(t *testing.T) {
	for _, failure := range []string{"error", "panic", "invalid"} {
		t.Run(failure, func(t *testing.T) {
			s := newSession(t, Config{Spec: fixtureSpec("echo"), Transform: func(context.Context, []byte, []byte) ([]byte, error) {
				switch failure {
				case "error":
					return nil, errors.New("storage unavailable")
				case "panic":
					panic("storage panic")
				default:
					return []byte("bad JSON"), nil
				}
			}})
			s.send(t, "{\"id\":1,\"method\":\"ping\"}\n")
			if err := s.finish(t); err == nil || !strings.Contains(err.Error(), "transform response") {
				t.Fatalf("transform failure escaped: %v", err)
			}
			if !strings.Contains(s.stderr.buf.String(), "transform response") {
				t.Fatal("missing transform diagnostic")
			}
		})
	}
}

func TestCancellationSettlesSlowTransformAndDescendants(t *testing.T) {
	started, stopped := make(chan struct{}), make(chan struct{})
	s := newSession(t, Config{Spec: fixtureSpec("echo"), Transform: func(ctx context.Context, _, _ []byte) ([]byte, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	}})
	s.send(t, "{\"id\":1,\"method\":\"ping\"}\n")
	<-started
	s.cancel()
	if err := s.finish(t); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel result: %v", err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("transform remained active after Run")
	}

	heartbeat := filepath.Join(t.TempDir(), "heartbeat")
	s = newSession(t, Config{Spec: fixtureSpec("tree", heartbeat)})
	awaitHeartbeat(t, heartbeat)
	s.cancel()
	_ = s.finish(t)
	assertHeartbeatStopped(t, heartbeat)
}

func TestWindowsParentDeathClosesOwnedJob(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows job parent-death contract")
	}
	heartbeat := filepath.Join(t.TempDir(), "heartbeat")
	cmd := exec.Command(os.Args[0], "--proxy-fixture", "relay-tree", heartbeat)
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	awaitHeartbeat(t, heartbeat)
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	assertHeartbeatStopped(t, heartbeat)
}

func TestInjectedUpstreamUsesSameRelay(t *testing.T) {
	s := newSession(t, Config{Start: func(ctx context.Context) (*Upstream, error) {
		inR, inW := io.Pipe()
		outR, outW := io.Pipe()
		done := make(chan error, 1)
		var once sync.Once
		closeUpstream := func() { once.Do(func() { _ = inR.Close(); _ = outW.Close() }) }
		go func() {
			err := eachLine(inR, func(line []byte) error {
				_, err := outW.Write([]byte(`{"id":7,"result":"in-process"}` + "\n"))
				return err
			})
			_ = outW.Close()
			done <- err
		}()
		return &Upstream{Input: inW, Output: outR, Wait: func() error { return <-done }, Close: closeUpstream}, nil
	}})
	s.send(t, "{\"id\":7,\"method\":\"ping\"}\n")
	if got := resultText(t, s.receive(t)); got != `"in-process"` {
		t.Fatalf("factory output changed: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
}

func TestBrokenProtocolOutputClosesInputPump(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	inputR, inputW := io.Pipe()
	defer inputW.Close()
	outputR, outputW := io.Pipe()
	_ = outputR.Close()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, Config{Spec: fixtureSpec("server"), Input: inputR, Output: outputW}) }()
	select {
	case err := <-done:
		if err == nil || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("broken stdout did not close promptly: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("broken stdout left relay hanging")
	}
	if _, err := inputW.Write([]byte("x")); err == nil {
		t.Fatal("input pump remained writable")
	}
}

func TestBrokenUpstreamInputClosesClientWithInputStillOpen(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("stdin-eof")})
	if got := s.receive(t); !bytes.Contains(got, []byte(`"ready"`)) {
		t.Fatalf("missing readiness message: %s", got)
	}
	// More than every OS pipe buffer, so a downstream broken pipe must propagate.
	s.send(t, "{\"method\":\"notify\",\"params\":\""+strings.Repeat("x", 1024*1024)+"\"}\n")
	select {
	case err := <-s.done:
		if err == nil {
			t.Fatal("broken upstream stdin reported success")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("broken upstream stdin was hidden by the process input copy")
	}
}

func awaitHeartbeat(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("descendant never started")
}

func assertHeartbeatStopped(t *testing.T, path string) {
	t.Helper()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("owned descendant survived: before=%q after=%q err=%v", before, after, err)
	}
}
