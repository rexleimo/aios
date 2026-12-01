package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

type ttyFixture struct {
	master, borrowed   *os.File
	fd                 int
	path               string
	status, descriptor int
	termios            *unix.Termios
}

func ttyOpen(t *testing.T, minimum, timeout uint8) *ttyFixture {
	t.Helper()
	master, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal("PTY_TEST_INFRA open master:", err)
	}
	m := os.NewFile(uintptr(master), "owned-tty-master")
	t.Cleanup(func() { _ = m.Close() })
	if err = unix.IoctlSetPointerInt(master, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal("PTY_TEST_INFRA unlock:", err)
	}
	number, err := unix.IoctlGetInt(master, unix.TIOCGPTN)
	if err != nil {
		t.Fatal("PTY_TEST_INFRA number:", err)
	}
	name := fmt.Sprintf("/dev/pts/%d", number)
	slave, err := unix.Open(name, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal("PTY_TEST_INFRA slave:", err)
	}
	borrowed := os.NewFile(uintptr(slave), "borrowed-owned-tty")
	t.Cleanup(func() { _ = borrowed.Close() })
	termios, err := unix.IoctlGetTermios(slave, unix.TCGETS)
	if err != nil {
		t.Fatal("PTY_TEST_INFRA termios:", err)
	}
	termios.Lflag &^= unix.ICANON | unix.ECHO
	termios.Cc[unix.VMIN], termios.Cc[unix.VTIME] = minimum, timeout
	if err = unix.IoctlSetTermios(slave, unix.TCSETS, termios); err != nil {
		t.Fatal("PTY_TEST_INFRA configure:", err)
	}
	termios, err = unix.IoctlGetTermios(slave, unix.TCGETS)
	if err != nil {
		t.Fatal("PTY_TEST_INFRA snapshot:", err)
	}
	status, err := unix.FcntlInt(uintptr(slave), unix.F_GETFL, 0)
	if err != nil {
		t.Fatal("PTY_TEST_INFRA status:", err)
	}
	descriptor, err := unix.FcntlInt(uintptr(slave), unix.F_GETFD, 0)
	if err != nil {
		t.Fatal("PTY_TEST_INFRA descriptor:", err)
	}
	return &ttyFixture{m, borrowed, slave, name, status, descriptor, termios}
}

type ttyReadResult struct {
	n    int
	data []byte
	err  error
}
type ttyReadWorker struct {
	tid    int
	done   chan ttyReadResult
	exited chan struct{}
	result *ttyReadResult
}

func ttyRead(input io.Reader) *ttyReadWorker {
	worker := &ttyReadWorker{done: make(chan ttyReadResult, 1), exited: make(chan struct{})}
	identity := make(chan int, 1)
	go func() {
		runtime.LockOSThread()
		identity <- unix.Gettid()
		buffer := make([]byte, 8)
		n, err := input.Read(buffer)
		worker.done <- ttyReadResult{n, append([]byte(nil), buffer[:n]...), err}
		runtime.UnlockOSThread()
		close(worker.exited)
	}()
	worker.tid = <-identity
	return worker
}

// Observe real admission without requiring a future implementation to block.
// Initial timed input accepts either the PTY read syscall or a valid short A.
func ttyAdmission(fixture *ttyFixture, worker *ttyReadWorker, mode string) (string, error) {
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case result := <-worker.done:
			worker.result = &result
			if mode != "idle" && result.n == 1 && bytes.Equal(result.data, []byte("A")) && result.err == nil {
				return "short-A", nil
			}
			return "", fmt.Errorf("unexpected pre-close read: n=%d data=%q err=%v", result.n, result.data, result.err)
		default:
		}
		queued, err := unix.IoctlGetInt(fixture.fd, unix.TIOCINQ)
		if err != nil {
			return "", err
		}
		body, err := os.ReadFile(fmt.Sprintf("/proc/self/task/%d/syscall", worker.tid))
		if err != nil {
			return "", err
		}
		fields := strings.Fields(string(body))
		if len(fields) >= 2 {
			number, parse := strconv.ParseInt(fields[0], 0, 64)
			if parse == nil {
				if number == int64(unix.SYS_READ) && queued == 0 && mode == "timed" {
					fd, parse := strconv.ParseInt(fields[1], 0, 64)
					name, linkErr := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
					if parse == nil && linkErr == nil && int(fd) != fixture.fd && name == fixture.path {
						return fmt.Sprintf("SYS_READ tty-fd=%d queue=0", fd), nil
					}
				}
				poll := number == int64(unix.SYS_POLL) || number == int64(unix.SYS_PPOLL)
				if poll && ((mode == "zero" && queued == 1) || (mode == "idle" && queued == 0)) {
					return fmt.Sprintf("POLL queue=%d", queued), nil
				}
			}
		}
		select {
		case <-deadline.C:
			return "", fmt.Errorf("admission barrier absent: mode=%s queued=%d", mode, queued)
		case <-tick.C:
		}
	}
}

func ttyJoin(t *testing.T, fixture *ttyFixture, input io.Closer, workers []*ttyReadWorker) ([]byte, bool) {
	t.Helper()
	closed := make(chan error, 1)
	start := time.Now()
	go func() { closed <- input.Close() }()
	released := false
	select {
	case err := <-closed:
		if err != nil {
			t.Error("PTY_CLOSE_ERROR:", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("PTY_CLOSE_DID_NOT_JOIN: original ten-second bound; no additional byte supplied")
		released = true
		// Failure already recorded. B only retires the old blocked syscall.
		if _, err := fixture.master.Write([]byte("B")); err != nil {
			t.Error("PTY_TEST_INFRA release:", err)
		}
		select {
		case err := <-closed:
			if err != nil {
				t.Error("PTY_CLOSE_ERROR after failed assertion:", err)
			}
		case <-time.After(time.Second):
			_ = fixture.master.Close()
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("PTY_TEST_INFRA Close did not join after owned peer close")
			}
		}
	}
	var data []byte
	for _, worker := range workers {
		if worker.result == nil {
			select {
			case result := <-worker.done:
				worker.result = &result
			case <-time.After(time.Second):
				t.Fatal("PTY_TEST_INFRA Read survived cleanup")
			}
		}
		result := worker.result
		data = append(data, result.data...)
		if result.n != len(result.data) || result.n < 0 || result.n > 8 {
			t.Error("PTY_READ_INVALID_RESULT")
		}
		if result.err != nil && !errors.Is(result.err, os.ErrClosed) {
			t.Errorf("PTY_READ_ERROR: %v", result.err)
		}
		select {
		case <-worker.exited:
		case <-time.After(time.Second):
			t.Fatal("PTY_TEST_INFRA read worker did not exit")
		}
	}
	if err := input.Close(); err != nil {
		t.Error("PTY_REPEAT_CLOSE_ERROR:", err)
	}
	t.Logf("PTY_JOIN waitMs=%d cleanupReleaseB=%v data=%q workersJoined=%d", time.Since(start).Milliseconds(), released, data, len(workers))
	return data, released
}

func ttyVerifyBorrowed(t *testing.T, fixture *ttyFixture, owned []byte, failedRelease bool) {
	t.Helper()
	var residual []byte
	for {
		queued, err := unix.IoctlGetInt(fixture.fd, unix.TIOCINQ)
		if err != nil {
			t.Fatal("PTY_BORROWED_HANDLE_LOST:", err)
		}
		if queued == 0 {
			break
		}
		buffer := make([]byte, 1)
		n, err := unix.Read(fixture.fd, buffer)
		if err != nil || n != 1 {
			t.Fatal("PTY_RESIDUAL_READ:", n, err)
		}
		residual = append(residual, buffer[:n]...)
	}
	combined := append(append([]byte(nil), owned...), residual...)
	if bytes.Count(combined, []byte("A")) != 1 {
		t.Errorf("PTY_A_ACCOUNTING: owned=%q residual=%q", owned, residual)
	}
	if !failedRelease && !bytes.Equal(combined, []byte("A")) {
		t.Errorf("PTY_EXTRA_DATA: %q", combined)
	}
	status, err := unix.FcntlInt(uintptr(fixture.fd), unix.F_GETFL, 0)
	if err != nil || status != fixture.status {
		t.Error("PTY_BORROWED_STATUS_CHANGED:", err)
	}
	descriptor, err := unix.FcntlInt(uintptr(fixture.fd), unix.F_GETFD, 0)
	if err != nil || descriptor != fixture.descriptor {
		t.Error("PTY_BORROWED_DESCRIPTOR_CHANGED:", err)
	}
	termios, err := unix.IoctlGetTermios(fixture.fd, unix.TCGETS)
	if err != nil || !reflect.DeepEqual(termios, fixture.termios) {
		t.Error("PTY_BORROWED_TERMIOS_CHANGED:", err)
	}
	want := []byte("borrowed-reuse:\x00\xff🙂\n")
	if _, err := fixture.master.Write(want); err != nil {
		t.Fatal("PTY_BORROWED_WRITE:", err)
	}
	got := make([]byte, len(want))
	if _, err := io.ReadFull(fixture.borrowed, got); err != nil || !bytes.Equal(got, want) {
		t.Fatal("PTY_BORROWED_REUSE:", err, got)
	}
	t.Logf("PTY_BORROWED AExactlyOnce=true flagsAndFullTermiosUnchanged=true exactReuse=true residual=%q", residual)
}

func TestOwnedTimedPTYClose(t *testing.T) {
	for _, timeout := range []uint8{255, 0} {
		t.Run(fmt.Sprintf("VMIN2_VTIME%d", timeout), func(t *testing.T) {
			fixture := ttyOpen(t, 2, timeout)
			input := newLazyStdin(fixture.borrowed)
			worker := ttyRead(input)
			workers := []*ttyReadWorker{worker}
			if _, err := fixture.master.Write([]byte("A")); err != nil {
				t.Fatal("PTY_TEST_INFRA input A:", err)
			}
			mode := "timed"
			if timeout == 0 {
				mode = "zero"
			}
			barrier, err := ttyAdmission(fixture, worker, mode)
			if err != nil {
				t.Error("PTY_TEST_INFRA admission:", err)
			}
			if barrier == "short-A" {
				worker = ttyRead(input)
				workers = append(workers, worker)
				barrier, err = ttyAdmission(fixture, worker, "idle")
				if err != nil {
					t.Error("PTY_TEST_INFRA idle admission:", err)
				}
				barrier = "short-A then " + barrier
			}
			t.Logf("PTY_ADMISSION VMIN=2 VTIME=%d barrier=%s", timeout, barrier)
			data, failedRelease := ttyJoin(t, fixture, input, workers)
			ttyVerifyBorrowed(t, fixture, data, failedRelease)
		})
	}
}
