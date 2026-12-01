package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func descriptorCount(t *testing.T) int {
	t.Helper()
	files, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(files)
}

func joined[T any](t *testing.T, channel <-chan T) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(time.Second):
		t.Fatal("owned operation did not join")
	}
	var zero T
	return zero
}

func borrowedReusable(t *testing.T, reader, writer *os.File) {
	t.Helper()
	want := []byte("borrowed-still-readable\x00\xff\n")
	if _, err := writer.Write(want); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(want))
	if _, err := io.ReadFull(reader, got); err != nil || !bytes.Equal(got, want) {
		t.Fatal("borrowed stream changed", err)
	}
}

func TestLazyZeroReadAndCloseBeforeReadAcquireNothing(t *testing.T) {
	reader, writer, _ := fixture(t, "socket")
	stdin := os.Stdin
	before := descriptorCount(t)
	beforeFlags, beforeFD := flags(t, reader)
	input := newLazyStdin(reader)
	var calls atomic.Int32
	input.open = func(source *os.File) (io.ReadCloser, error) { calls.Add(1); return newTransportInput(source) }
	for _, buffer := range [][]byte{nil, {}, make([]byte, 0, 64)} {
		if n, err := input.Read(buffer); n != 0 || err != nil {
			t.Fatal(n, err)
		}
	}
	if calls.Load() != 0 || descriptorCount(t) != before {
		t.Fatal("zero Read acquired resources")
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := input.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if _, err := input.Read(nil); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if calls.Load() != 0 || descriptorCount(t) != before {
		t.Fatal("Close-before-Read acquired resources")
	}
	afterFlags, afterFD := flags(t, reader)
	if beforeFlags != afterFlags || beforeFD != afterFD || stdin != os.Stdin {
		t.Fatal("borrowed/global state changed")
	}
	borrowedReusable(t, reader, writer)
}

func TestLazyInitializationFailureIsStickyAndRetiresPartialOwnedFDs(t *testing.T) {
	t.Run("partial-owned-initialization", func(t *testing.T) {
		reader, writer, _ := fixture(t, "pipe")
		before := descriptorCount(t)
		failed := errors.New("controlled initialization failure after actual owned acquisition")
		input := newLazyStdin(reader)
		var calls int
		input.open = func(source *os.File) (io.ReadCloser, error) {
			calls++
			inner, err := newTransportInput(source)
			if err != nil {
				return nil, err
			}
			if descriptorCount(t) != before+3 {
				t.Fatal("actual duplicate+wake descriptors absent")
			}
			return inner, failed
		}
		for iteration := 0; iteration < 3; iteration++ {
			if n, err := input.Read(make([]byte, 1)); n != 0 || !errors.Is(err, failed) {
				t.Fatal(n, err)
			}
			if descriptorCount(t) != before {
				t.Fatal("partial owned descriptors leaked")
			}
		}
		if err := input.Close(); err != nil {
			t.Fatal(err)
		}
		if calls != 1 || descriptorCount(t) != before {
			t.Fatal("failure retried or leaked")
		}
		borrowedReusable(t, reader, writer)
	})
	t.Run("actual-closed-source", func(t *testing.T) {
		reader, _, _ := fixture(t, "socket")
		reader.Close()
		before := descriptorCount(t)
		_, expected := newTransportInput(reader)
		if expected == nil {
			t.Fatal("closed source initialized")
		}
		input := newLazyStdin(reader)
		for iteration := 0; iteration < 3; iteration++ {
			if n, err := input.Read(make([]byte, 1)); n != 0 || !errors.Is(err, expected) || err.Error() != expected.Error() {
				t.Fatal("constructor error changed", n, err, expected)
			}
		}
		if err := input.Close(); err != nil {
			t.Fatal(err)
		}
		if descriptorCount(t) != before {
			t.Fatal("actual source failure leaked")
		}
	})
}

func TestLazyFirstReadInitializationOrdersAgainstClose(t *testing.T) {
	reader, writer, _ := fixture(t, "socket")
	before := descriptorCount(t)
	input := newLazyStdin(reader)
	acquired, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	input.open = func(source *os.File) (io.ReadCloser, error) {
		calls.Add(1)
		inner, err := newTransportInput(source)
		if err != nil {
			return nil, err
		}
		close(acquired)
		<-release
		return inner, nil
	}
	readDone := make(chan error, 1)
	go func() { _, err := input.Read(make([]byte, 1)); readDone <- err }()
	joined(t, acquired)
	if descriptorCount(t) != before+3 {
		t.Fatal("first Read did not acquire actual resources")
	}
	closeEntered, closeDone := make(chan struct{}), make(chan error, 1)
	go func() { close(closeEntered); closeDone <- input.Close() }()
	joined(t, closeEntered)
	select {
	case <-closeDone:
		t.Fatal("Close passed incomplete initialization")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if err := joined(t, closeDone); err != nil {
		t.Fatal(err)
	}
	if err := joined(t, readDone); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if calls.Load() != 1 || descriptorCount(t) != before {
		t.Fatal("initialization/Close lost resources")
	}
	borrowedReusable(t, reader, writer)
}

func TestLazyConcurrentFirstReadersInitializeExactlyOnce(t *testing.T) {
	reader, writer, _ := fixture(t, "socket")
	before := descriptorCount(t)
	input := newLazyStdin(reader)
	var calls atomic.Int32
	input.open = func(source *os.File) (io.ReadCloser, error) { calls.Add(1); return newTransportInput(source) }
	start := make(chan struct{})
	type observation struct {
		n     int
		err   error
		value byte
	}
	done := make(chan observation, 8)
	for iteration := 0; iteration < 8; iteration++ {
		go func() {
			<-start
			buffer := make([]byte, 1)
			n, err := input.Read(buffer)
			done <- observation{n, err, buffer[0]}
		}()
	}
	close(start)
	if _, err := writer.Write([]byte("12345678")); err != nil {
		t.Fatal(err)
	}
	seen := map[byte]bool{}
	for iteration := 0; iteration < 8; iteration++ {
		result := joined(t, done)
		if result.n != 1 || result.err != nil || seen[result.value] {
			t.Fatal("concurrent reads changed bytes", result)
		}
		seen[result.value] = true
	}
	if calls.Load() != 1 || len(seen) != 8 {
		t.Fatal("multiple initializations or missing data")
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	if descriptorCount(t) != before {
		t.Fatal("concurrent reader descriptors leaked")
	}
	borrowedReusable(t, reader, writer)
}
