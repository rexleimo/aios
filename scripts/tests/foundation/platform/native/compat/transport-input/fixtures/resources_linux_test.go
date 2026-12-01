package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func flags(t *testing.T, file *os.File) (int, int) {
	t.Helper()
	control, err := file.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var status, descriptor int
	var operationErr error
	err = control.Control(func(fd uintptr) {
		status, operationErr = unix.FcntlInt(fd, unix.F_GETFL, 0)
		if operationErr == nil {
			descriptor, operationErr = unix.FcntlInt(fd, unix.F_GETFD, 0)
		}
	})
	if err != nil || operationErr != nil {
		t.Fatal(err, operationErr)
	}
	return status, descriptor
}

func fixture(t *testing.T, kind string) (*os.File, *os.File, *unix.Termios) {
	t.Helper()
	var reader, writer *os.File
	var termios *unix.Termios
	switch kind {
	case "socket":
		pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
		if err != nil {
			t.Fatal(err)
		}
		reader, writer = os.NewFile(uintptr(pair[0]), "borrowed-socket"), os.NewFile(uintptr(pair[1]), "owned-peer")
	case "pipe":
		pair := []int{-1, -1}
		if err := unix.Pipe(pair); err != nil {
			t.Fatal(err)
		}
		reader, writer = os.NewFile(uintptr(pair[0]), "borrowed-pipe"), os.NewFile(uintptr(pair[1]), "owned-writer")
	case "pty-canonical", "pty-raw":
		master, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err = unix.IoctlSetPointerInt(master, unix.TIOCSPTLCK, 0); err != nil {
			unix.Close(master)
			t.Fatal(err)
		}
		number, err := unix.IoctlGetInt(master, unix.TIOCGPTN)
		if err != nil {
			unix.Close(master)
			t.Fatal(err)
		}
		slave, err := unix.Open(fmt.Sprintf("/dev/pts/%d", number), unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
		if err != nil {
			unix.Close(master)
			t.Fatal(err)
		}
		termios, err = unix.IoctlGetTermios(slave, unix.TCGETS)
		if err != nil {
			unix.Close(master)
			unix.Close(slave)
			t.Fatal(err)
		}
		termios.Lflag &^= unix.ECHO
		if kind == "pty-raw" {
			termios.Lflag &^= unix.ICANON
			termios.Cc[unix.VMIN] = 1
			termios.Cc[unix.VTIME] = 0
		}
		if err = unix.IoctlSetTermios(slave, unix.TCSETS, termios); err != nil {
			unix.Close(master)
			unix.Close(slave)
			t.Fatal(err)
		}
		reader, writer = os.NewFile(uintptr(slave), "borrowed-pty"), os.NewFile(uintptr(master), "owned-pty-master")
	default:
		t.Fatal("unknown owned resource fixture")
	}
	t.Cleanup(func() { reader.Close(); writer.Close() })
	return reader, writer, termios
}

func pendingClose(t *testing.T, input io.ReadCloser) {
	t.Helper()
	done := make(chan error, 1)
	go func() { _, err := input.Read(make([]byte, 64)); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("idle Read unexpectedly settled: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	closed := make(chan error, 1)
	go func() { closed <- input.Close() }()
	if err := joined(t, closed); err != nil {
		t.Fatal(err)
	}
	if err := joined(t, done); !errors.Is(err, os.ErrClosed) {
		t.Fatal("Read survived Close", err)
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOwnedSourceFlagsBytesCancelAndBorrowedReuse(t *testing.T) {
	for _, kind := range []string{"socket", "pipe", "pty-canonical", "pty-raw"} {
		t.Run(kind, func(t *testing.T) {
			reader, writer, termios := fixture(t, kind)
			beforeFlags, beforeFD := flags(t, reader)
			input := newLazyStdin(reader)
			message := []byte("byte-pass-\x00\xff\n")
			if _, err := writer.Write(message); err != nil {
				t.Fatal(err)
			}
			got := make([]byte, len(message))
			if _, err := io.ReadFull(input, got); err != nil || !bytes.Equal(got, message) {
				t.Fatal("bytes changed", err)
			}
			pendingClose(t, input)
			afterFlags, afterFD := flags(t, reader)
			if beforeFlags != afterFlags || beforeFD != afterFD {
				t.Fatal("borrowed flags changed")
			}
			if termios != nil {
				control, err := reader.SyscallConn()
				if err != nil {
					t.Fatal(err)
				}
				var actual *unix.Termios
				var operationErr error
				if err = control.Control(func(fd uintptr) { actual, operationErr = unix.IoctlGetTermios(int(fd), unix.TCGETS) }); err != nil || operationErr != nil {
					t.Fatal(err, operationErr)
				}
				if !reflect.DeepEqual(actual, termios) {
					t.Fatal("borrowed termios changed")
				}
			}
			borrowedReusable(t, reader, writer)
		})
	}
}

func TestPipeAndSocketDrainEOF(t *testing.T) {
	for _, kind := range []string{"socket", "pipe"} {
		t.Run(kind, func(t *testing.T) {
			reader, writer, _ := fixture(t, kind)
			input := newLazyStdin(reader)
			defer input.Close()
			want := []byte("first\x00\xff\nlast-without-newline")
			if _, err := writer.Write(want); err != nil {
				t.Fatal(err)
			}
			writer.Close()
			got, err := io.ReadAll(input)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatal("bytes/EOF changed", err)
			}
		})
	}
}

func TestRegularFileBytesEOFAndBorrowedLifetime(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "input-")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	want := []byte("\x00\xff\nregular-file")
	if _, err = file.Write(want); err != nil {
		t.Fatal(err)
	}
	if _, err = file.Seek(3, 0); err != nil {
		t.Fatal(err)
	}
	before, fd := flags(t, file)
	input := newLazyStdin(file)
	got, err := io.ReadAll(input)
	if err != nil || !bytes.Equal(got, want[3:]) {
		t.Fatal("initial position/bytes/EOF changed", err)
	}
	if err = input.Close(); err != nil {
		t.Fatal(err)
	}
	after, afterFD := flags(t, file)
	if before != after || fd != afterFD {
		t.Fatal("file flags changed")
	}
	if position, err := file.Seek(0, io.SeekCurrent); err != nil || position != int64(len(want)) {
		t.Fatal("shared position changed", position, err)
	}
	file.Seek(0, 0)
	got, err = io.ReadAll(file)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("borrowed file invalid", err)
	}
}

func TestCloseBeforeReadAndReadDataCloseRaces(t *testing.T) {
	for iteration := 0; iteration < 64; iteration++ {
		reader, writer, _ := fixture(t, "socket")
		input := newLazyStdin(reader)
		var group sync.WaitGroup
		group.Add(3)
		go func() { defer group.Done(); _, _ = input.Read(make([]byte, 8)) }()
		go func() { defer group.Done(); writer.Write([]byte("r")) }()
		go func() { defer group.Done(); input.Close() }()
		done := make(chan struct{})
		go func() { group.Wait(); close(done) }()
		joined(t, done)
		reader.Close()
		writer.Close()
		input.Close()
		if _, err := input.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
			t.Fatal(err)
		}
	}
}

func TestOwnedDescriptorsCloseWithoutReuseDamage(t *testing.T) {
	reader, writer, _ := fixture(t, "socket")
	before := descriptorCount(t)
	input, err := newTransportInput(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err = input.Close(); err != nil {
		t.Fatal(err)
	}
	if descriptorCount(t) != before {
		t.Fatal("owned descriptors leaked")
	}
	pair := []int{-1, -1}
	if err = unix.Pipe(pair); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pair[0])
	defer unix.Close(pair[1])
	input.Close()
	if _, err = unix.Write(pair[1], []byte("safe")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 4)
	if _, err = unix.Read(pair[0], got); err != nil || string(got) != "safe" {
		t.Fatal("reused FD corrupted", err)
	}
	borrowedReusable(t, reader, writer)
}
