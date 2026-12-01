package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

type heldReadReturn struct {
	inner                               io.ReadCloser
	entered, returning, release, closed chan struct{}
	closes                              atomic.Int32
	failure                             error
}

func (input *heldReadReturn) Read(buffer []byte) (int, error) {
	close(input.entered)
	n, err := input.inner.Read(buffer)
	close(input.returning)
	<-input.release
	return n, err
}

func (input *heldReadReturn) Close() error {
	input.closes.Add(1)
	err := input.inner.Close()
	close(input.closed)
	if err != nil {
		return err
	}
	return input.failure
}

func TestLazyConcurrentCloseWaitsForAdmittedReadReturn(t *testing.T) {
	reader, writer, _ := fixture(t, "socket")
	before := descriptorCount(t)
	inner, err := newTransportInput(reader)
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("controlled close result after actual descriptor cleanup")
	held := &heldReadReturn{inner: inner, entered: make(chan struct{}), returning: make(chan struct{}), release: make(chan struct{}), closed: make(chan struct{}), failure: failure}
	input := newLazyStdin(reader)
	input.open = func(*os.File) (io.ReadCloser, error) { return held, nil }
	readDone := make(chan error, 1)
	go func() { _, err := input.Read(make([]byte, 8)); readDone <- err }()
	joined(t, held.entered)
	closed := make(chan error, 8)
	var start sync.WaitGroup
	start.Add(8)
	for iteration := 0; iteration < 8; iteration++ {
		go func() { start.Done(); closed <- input.Close() }()
	}
	start.Wait()
	joined(t, held.closed)
	joined(t, held.returning)
	select {
	case <-closed:
		t.Fatal("Close returned before admitted outer Read")
	case <-time.After(20 * time.Millisecond):
	}
	close(held.release)
	if err := joined(t, readDone); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	for iteration := 0; iteration < 8; iteration++ {
		if err := joined(t, closed); !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
	if err := input.Close(); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if held.closes.Load() != 1 || descriptorCount(t) != before {
		t.Fatal("repeat Close lost once/join/FD contract")
	}
	borrowedReusable(t, reader, writer)
}

type ownedCloseResult struct {
	io.ReadCloser
	result error
}

func (input ownedCloseResult) Close() error {
	if err := input.ReadCloser.Close(); err != nil {
		return err
	}
	return input.result
}

type ownedReadResult struct {
	io.ReadCloser
	result error
}

func (input ownedReadResult) Read(buffer []byte) (int, error) {
	n, err := input.ReadCloser.Read(buffer)
	if err != nil {
		return n, err
	}
	return n, input.result
}

func TestLazyReadAndCloseErrorsArePreserved(t *testing.T) {
	t.Run("read-data-and-error", func(t *testing.T) {
		reader, writer, _ := fixture(t, "socket")
		before := descriptorCount(t)
		failure := errors.New("controlled read result after real input")
		input := newLazyStdin(reader)
		input.open = func(source *os.File) (io.ReadCloser, error) {
			inner, err := newTransportInput(source)
			if err != nil {
				return nil, err
			}
			return ownedReadResult{inner, failure}, nil
		}
		if _, err := writer.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
		buffer := make([]byte, 1)
		n, err := input.Read(buffer)
		if n != 1 || buffer[0] != 'x' || err != failure {
			t.Fatal("ROOT lazy Read changed data/error", n, buffer, err)
		}
		if err = input.Close(); err != nil {
			t.Fatal(err)
		}
		if descriptorCount(t) != before {
			t.Fatal("Read error cleanup leaked")
		}
		borrowedReusable(t, reader, writer)
	})
	t.Run("close-error-after-completed-read", func(t *testing.T) {
		reader, writer, _ := fixture(t, "socket")
		before := descriptorCount(t)
		failure := errors.New("controlled close result after real cleanup")
		input := newLazyStdin(reader)
		input.open = func(source *os.File) (io.ReadCloser, error) {
			inner, err := newTransportInput(source)
			if err != nil {
				return nil, err
			}
			return ownedCloseResult{inner, failure}, nil
		}
		writer.Write([]byte("x"))
		if _, err := io.ReadFull(input, make([]byte, 1)); err != nil {
			t.Fatal(err)
		}
		if err := input.Close(); err != failure {
			t.Fatal("ROOT lazy Close lost original result", err)
		}
		if err := input.Close(); err != failure {
			t.Fatal("repeat Close changed result", err)
		}
		if descriptorCount(t) != before {
			t.Fatal("Close error leaked")
		}
		borrowedReusable(t, reader, writer)
	})
	t.Run("constructor-error-without-owned-result", func(t *testing.T) {
		reader, writer, _ := fixture(t, "socket")
		before := descriptorCount(t)
		failure := errors.New("controlled unavailable owned acquisition")
		input := newLazyStdin(reader)
		calls := 0
		input.open = func(*os.File) (io.ReadCloser, error) { calls++; return nil, failure }
		for iteration := 0; iteration < 3; iteration++ {
			if n, err := input.Read(make([]byte, 1)); n != 0 || err != failure {
				t.Fatal(n, err)
			}
		}
		if err := input.Close(); err != nil {
			t.Fatal(err)
		}
		if calls != 1 || descriptorCount(t) != before {
			t.Fatal("failed acquisition retried or leaked", calls)
		}
		borrowedReusable(t, reader, writer)
	})
	t.Run("real-pipe-allocation-error", func(t *testing.T) {
		if os.Getenv("TRANSPORT_INPUT_LIMIT_CHILD") == "1" {
			limitedConstructor(t)
			return
		}
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		child := exec.CommandContext(ctx, executable, "-test.run=^TestLazyReadAndCloseErrorsArePreserved$/^real-pipe-allocation-error$", "-test.v")
		child.Env = append(os.Environ(), "TRANSPORT_INPUT_LIMIT_CHILD=1")
		output, err := child.CombinedOutput()
		if err != nil {
			t.Fatal("owned FD-limit child failed", err, string(output))
		}
		t.Log(string(output))
	})
}

func limitedConstructor(t *testing.T) {
	reader, writer, _ := fixture(t, "socket")
	beforeFlags, beforeFD := flags(t, reader)
	var original unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &original); err != nil {
		t.Fatal(err)
	}
	limited := original
	if limited.Cur > 64 {
		limited.Cur = 64
	}
	if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &limited); err != nil {
		t.Fatal(err)
	}
	defer unix.Setrlimit(unix.RLIMIT_NOFILE, &original)
	var fillers []int
	defer func() {
		for _, fd := range fillers {
			unix.Close(fd)
		}
	}()
	exhausted := false
	for iteration := 0; iteration < 128; iteration++ {
		fd, err := unix.Open("/dev/null", unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if errors.Is(err, unix.EMFILE) {
			exhausted = true
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		fillers = append(fillers, fd)
	}
	if !exhausted || len(fillers) == 0 {
		t.Fatal("owned FD exhaustion fixture not established")
	}
	available := fillers[len(fillers)-1]
	fillers = fillers[:len(fillers)-1]
	if err := unix.Close(available); err != nil {
		t.Fatal(err)
	}
	inner, err := newTransportInput(reader)
	if inner != nil || !errors.Is(err, unix.EMFILE) {
		t.Fatal("expected actual pipe allocation failure after Dup", inner, err)
	}
	if _, err = unix.FcntlInt(uintptr(available), unix.F_GETFD, 0); !errors.Is(err, unix.EBADF) {
		t.Fatal("ROOT constructor leaked duplicate", available, err)
	}
	afterFlags, afterFD := flags(t, reader)
	if beforeFlags != afterFlags || beforeFD != afterFD {
		t.Fatal("failed constructor changed source flags")
	}
	borrowedReusable(t, reader, writer)
	t.Logf("actual ROOT Dup used sole free FD %d; Pipe failed EMFILE and constructor retired it", available)
}

func TestLazyInitializedFDReuseSurvivesRepeatedClose(t *testing.T) {
	reader, writer, _ := fixture(t, "socket")
	before := descriptorCount(t)
	input := newLazyStdin(reader)
	if _, err := writer.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(input, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	retired := input.inner.(*posixInput).fd
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	if descriptorCount(t) != before {
		t.Fatal("initialized descriptor leak")
	}
	pair := []int{-1, -1}
	if err := unix.Pipe(pair); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pair[0])
	defer unix.Close(pair[1])
	if pair[0] != retired && pair[1] != retired {
		t.Fatal("numeric FD reuse fixture not established", retired, pair)
	}
	for iteration := 0; iteration < 8; iteration++ {
		if err := input.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := unix.Write(pair[1], []byte("safe")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 4)
	if _, err := unix.Read(pair[0], got); err != nil || string(got) != "safe" {
		t.Fatal("reused descriptor damaged", err)
	}
	borrowedReusable(t, reader, writer)
	t.Logf("actual retired FD %d reused by owned pipe %v; repeated lazy Close leaves it usable", retired, pair)
}
