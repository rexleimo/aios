//go:build windows || linux

package supervisor_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type stuckInput struct {
	release, done chan struct{}
	once          sync.Once
}

func (r *stuckInput) Read([]byte) (int, error) {
	<-r.release
	r.once.Do(func() { close(r.done) })
	return 0, io.EOF
}
func (r *stuckInput) Close() error { return nil }

type failingOutput struct{}

func (failingOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestCleanupFailureCannotProveCompletion(t *testing.T) {
	dir := t.TempDir()
	nonce := fmt.Sprintf("input-fault-%d-%d", os.Getpid(), time.Now().UnixNano())
	reader := &stuckInput{release: make(chan struct{}), done: make(chan struct{})}
	defer func() {
		select {
		case <-reader.release:
		default:
			close(reader.release)
		}
	}()
	run, err := process.StartOwned(context.Background(), process.Spec{Path: os.Args[0], Args: []string{"--join-fixture", "exit", dir, nonce, "group"}}, reader, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer run.Close()
	created := awaitReady(t, dir, nonce)
	handle, err := retain(created.PID)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	if err := os.WriteFile(filepath.Join(dir, "release"), []byte(nonce), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := run.Wait()
	if err == nil || result.InputJoined || result.State != "unprovable" || result.CleanupError == nil || !strings.Contains(err.Error(), "input copier did not join") {
		t.Fatalf("input fault was hidden: %+v %v", result, err)
	}
	if ended, err := handle.Ended(); err != nil || !ended {
		t.Fatal("descendant survived failed input join", ended, err)
	}
	close(reader.release)
	select {
	case <-reader.done:
	case <-time.After(time.Second):
		t.Fatal("fault fixture input did not settle after release")
	}
	t.Log("uncooperative input rejected explicitly; manual release joins fixture only, never upgrades failed result")
}

func TestCaptureWriteErrorPropagatesAfterJoining(t *testing.T) {
	dir := t.TempDir()
	nonce := fmt.Sprintf("output-fault-%d-%d", os.Getpid(), time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	run, err := process.StartOwned(ctx, process.Spec{Path: os.Args[0], Args: []string{"--join-fixture", "exit", dir, nonce, "group"}}, nil, failingOutput{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer run.Close()
	created := awaitReady(t, dir, nonce)
	handle, err := retain(created.PID)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	if err := os.WriteFile(filepath.Join(dir, "release"), []byte(nonce), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := run.Wait()
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("capture write failure lost: %+v %v", result, err)
	}
	if !result.OwnedTreeGone || !result.InputJoined || !result.ReadersJoined {
		t.Fatal("capture failure returned without joining", result)
	}
	if ended, err := handle.Ended(); err != nil || !ended {
		t.Fatal("owned identity alive after write failure", ended, err)
	}
}
