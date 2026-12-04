//go:build darwin

// Package supervisor supplies process-group ownership, kqueue exit observation,
// and bounded child reaping for isolated workers on macOS (Darwin).
package supervisor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const Supported = true

const (
	darwinWakeIdent      uint64        = 1
	darwinTermGrace      time.Duration = 200 * time.Millisecond
	darwinOrphanGrace    time.Duration = 100 * time.Millisecond
	darwinJoinDeadline   time.Duration = 5 * time.Second
	darwinInitialBackoff time.Duration = 2 * time.Millisecond
	darwinMaxBackoff     time.Duration = 25 * time.Millisecond
)

func Pipe(fd uintptr) (*os.File, error) {
	if err := unix.SetNonblock(int(fd), true); err != nil {
		return nil, err
	}
	return os.NewFile(fd, "process-supervisor-pipe"), nil
}

// Enable succeeds on Darwin: the worker already runs in its own isolated
// process group (Setpgid: true) and manages targets by process group.
func Enable() error { return nil }

// Observation monitors a process exit via Darwin kqueue (EVFILT_PROC/NOTE_EXIT)
// without polling and without prematurely reaping the child.
type Observation struct {
	mu     sync.Mutex
	kq     int
	exited bool
	closed bool
}

func Open(pid int) (*Observation, error) {
	if pid <= 0 {
		return nil, unix.EINVAL
	}
	kq, err := unix.Kqueue()
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(kq)
	wake := []unix.Kevent_t{{
		Ident:  darwinWakeIdent,
		Filter: unix.EVFILT_USER,
		Flags:  unix.EV_ADD | unix.EV_CLEAR,
	}}
	if _, err := unix.Kevent(kq, wake, nil, nil); err != nil {
		_ = unix.Close(kq)
		return nil, err
	}
	proc := []unix.Kevent_t{{
		Ident:  uint64(pid),
		Filter: unix.EVFILT_PROC,
		Flags:  unix.EV_ADD | unix.EV_ONESHOT,
		Fflags: unix.NOTE_EXIT,
	}}
	if _, err := unix.Kevent(kq, proc, nil, nil); err != nil {
		_ = unix.Close(kq)
		if errors.Is(err, unix.ESRCH) {
			return &Observation{kq: -1, exited: true}, nil
		}
		return nil, err
	}
	return &Observation{kq: kq}, nil
}

func (o *Observation) Close() error {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return nil
	}
	o.closed = true
	kq := o.kq
	o.kq = -1
	o.mu.Unlock()
	if kq < 0 {
		return nil
	}
	wake := []unix.Kevent_t{{
		Ident:  darwinWakeIdent,
		Filter: unix.EVFILT_USER,
		Fflags: unix.NOTE_TRIGGER,
	}}
	_, _ = unix.Kevent(kq, wake, nil, nil)
	return unix.Close(kq)
}

func (o *Observation) Wait() error {
	o.mu.Lock()
	if o.exited {
		o.mu.Unlock()
		return nil
	}
	kq := o.kq
	o.mu.Unlock()
	if kq < 0 {
		return errors.New("process supervisor observation closed")
	}
	var events [1]unix.Kevent_t
	for {
		n, err := unix.Kevent(kq, nil, events[:], nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			o.mu.Lock()
			closed := o.closed
			o.mu.Unlock()
			if closed && errors.Is(err, unix.EBADF) {
				return errors.New("process supervisor observation closed")
			}
			return err
		}
		if n > 0 {
			if events[0].Filter == unix.EVFILT_PROC && events[0].Fflags&unix.NOTE_EXIT != 0 {
				return nil
			}
			if events[0].Filter == unix.EVFILT_USER {
				return errors.New("process supervisor observation closed")
			}
		}
	}
}

// Join keeps the root child unreaped while terminating its process group
// (SIGTERM -> SIGKILL), preventing PGID reuse before signaling, then reaps
// the root and any direct children within a bounded deadline.
func Join(cmd *exec.Cmd, stop <-chan struct{}, beforeWait func()) (error, error) {
	if cmd == nil || cmd.Process == nil || cmd.Process.Pid <= 0 {
		return nil, errors.New("invalid supervised process")
	}
	pgid := cmd.Process.Pid
	obs, openErr := Open(pgid)
	if openErr != nil {
		killErr := errors.Join(signalProcessGroup(pgid, syscall.SIGTERM), signalProcessGroup(pgid, syscall.SIGKILL))
		if beforeWait != nil {
			beforeWait()
		}
		waitErr := cmd.Wait()
		return waitErr, errors.Join(openErr, killErr, reapProcessGroup(pgid, time.Now().Add(darwinJoinDeadline)))
	}
	rootDone := make(chan error, 1)
	go func() { rootDone <- obs.Wait() }()

	var observed error
	rootExited := false
	select {
	case observed = <-rootDone:
		rootExited = true
	case <-stop:
	}

	termErr := signalProcessGroup(pgid, syscall.SIGTERM)
	var killErr error
	if !rootExited {
		select {
		case observed = <-rootDone:
			rootExited = true
		case <-time.After(darwinTermGrace):
			killErr = signalProcessGroup(pgid, syscall.SIGKILL)
			select {
			case observed = <-rootDone:
				rootExited = true
			case <-time.After(darwinJoinDeadline):
				_ = obs.Close()
				<-rootDone
				return errors.New("process root wait did not join"), errors.Join(termErr, killErr, errors.New("process root observation deadline"))
			}
		}
	}
	closeErr := obs.Close()
	if beforeWait != nil {
		beforeWait()
	}
	waitErr := cmd.Wait()
	var orphanKillErr error
	if groupAlive(pgid) {
		waitGroupExit(pgid, darwinOrphanGrace)
		if groupAlive(pgid) {
			orphanKillErr = signalProcessGroup(pgid, syscall.SIGKILL)
		}
	}
	reapErr := reapProcessGroup(pgid, time.Now().Add(darwinJoinDeadline))
	return waitErr, errors.Join(
		signalErrorAfterReap(termErr, reapErr),
		signalErrorAfterReap(killErr, reapErr),
		signalErrorAfterReap(orphanKillErr, reapErr),
		observed, closeErr, reapErr,
	)
}

func signalErrorAfterReap(signalErr, reapErr error) error {
	// Darwin can return EPERM for a group containing only zombies.
	// Discard it only after reaping proves that the group is gone.
	if reapErr == nil && errors.Is(signalErr, unix.EPERM) {
		return nil
	}
	return signalErr
}

func signalProcessGroup(pgid int, sig syscall.Signal) error {
	if pgid <= 0 {
		return nil
	}
	err := syscall.Kill(-pgid, sig)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func groupAlive(pgid int) bool {
	if pgid <= 0 {
		return false
	}
	err := syscall.Kill(-pgid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func waitGroupExit(pgid int, timeout time.Duration) {
	until := time.Now().Add(timeout)
	backoff := darwinInitialBackoff
	for groupAlive(pgid) {
		remaining := time.Until(until)
		if remaining <= 0 {
			return
		}
		if backoff > remaining {
			backoff = remaining
		}
		time.Sleep(backoff)
		backoff = nextBackoff(backoff)
	}
}

func reapProcessGroup(pgid int, until time.Time) error {
	backoff := darwinInitialBackoff
	for {
		reapedAll := false
		for {
			var status unix.WaitStatus
			pid, err := unix.Wait4(-1, &status, unix.WNOHANG, nil)
			if errors.Is(err, unix.EINTR) {
				continue
			}
			if errors.Is(err, unix.ECHILD) {
				reapedAll = true
				break
			}
			if err != nil {
				return fmt.Errorf("reap owned descendants: %w", err)
			}
			if pid <= 0 {
				break
			}
		}
		alive := groupAlive(pgid)
		if reapedAll && !alive {
			return nil
		}
		remaining := time.Until(until)
		if remaining <= 0 {
			if alive {
				return errors.New("owned process group still active at deadline")
			}
			return errors.New("owned descendants remain unreaped at deadline")
		}
		if alive {
			if err := signalProcessGroup(pgid, syscall.SIGKILL); err != nil && !errors.Is(err, unix.EPERM) {
				return err
			}
		}
		if backoff > remaining {
			backoff = remaining
		}
		time.Sleep(backoff)
		backoff = nextBackoff(backoff)
	}
}

func nextBackoff(current time.Duration) time.Duration {
	next := current * 2
	if next > darwinMaxBackoff {
		return darwinMaxBackoff
	}
	return next
}
