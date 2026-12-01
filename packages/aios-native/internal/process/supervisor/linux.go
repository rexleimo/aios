//go:build linux

// Package supervisor supplies kernel ownership and reaping for an isolated
// process worker. It must never enable subreaping in the caller's process.
package supervisor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const Supported = true

func Pipe(fd uintptr) (*os.File, error) {
	if err := unix.SetNonblock(int(fd), true); err != nil {
		return nil, err
	}
	return os.NewFile(fd, "process-supervisor-pipe"), nil
}

func Enable() error {
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("enable isolated process subreaper: %w", err)
	}
	return nil
}

type Observation struct{ fd int }

func Open(pid int) (*Observation, error) {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return nil, err
	}
	return &Observation{fd: fd}, nil
}
func (o *Observation) Close() error { return unix.Close(o.fd) }
func (o *Observation) Wait() error {
	poll := []unix.PollFd{{Fd: int32(o.fd), Events: unix.POLLIN}}
	for {
		_, err := unix.Poll(poll, -1)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		if poll[0].Revents&unix.POLLIN != 0 {
			return nil
		}
		return errors.New("process supervisor observation failed")
	}
}

// WNOWAIT pins the root identity until the sole group signal is sent. After
// Cmd.Wait reaps the root, only pidfds of this subreaper's own adopted children
// may receive signals; historical/recovered PIDs never carry authority.
func Join(cmd *exec.Cmd, stop <-chan struct{}, beforeWait func()) (error, error) {
	rootDone := make(chan error, 1)
	go func() {
		var info unix.Siginfo
		var err error
		for {
			err = unix.Waitid(unix.P_PID, cmd.Process.Pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
			if !errors.Is(err, unix.EINTR) {
				break
			}
		}
		rootDone <- err
	}()
	var observed error
	rootExited := false
	select {
	case observed = <-rootDone:
		rootExited = true
	case <-stop:
	}
	killErr := unix.Kill(-cmd.Process.Pid, unix.SIGKILL)
	if errors.Is(killErr, unix.ESRCH) {
		killErr = nil
	}
	if !rootExited {
		select {
		case observed = <-rootDone:
		case <-time.After(5 * time.Second):
			return errors.New("process root wait did not join"), errors.Join(killErr, errors.New("process root observation deadline"))
		}
	}
	beforeWait()
	waitErr := cmd.Wait()
	return waitErr, errors.Join(killErr, observed, reapAdopted(time.Now().Add(5*time.Second)))
}

func reapAdopted(until time.Time) error {
	backoff := 2 * time.Millisecond
	for {
		var state unix.WaitStatus
		pid, err := unix.Wait4(-1, &state, unix.WNOHANG, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if errors.Is(err, unix.ECHILD) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reap owned descendants: %w", err)
		}
		if pid > 0 {
			continue
		}
		remaining := time.Until(until)
		if remaining <= 0 {
			return errors.New("owned descendants remain unreaped at deadline")
		}
		if err := terminateAdopted(); err != nil {
			return err
		}
		if backoff > remaining {
			backoff = remaining
		}
		time.Sleep(backoff)
		if backoff < 25*time.Millisecond {
			backoff *= 2
			if backoff > 25*time.Millisecond {
				backoff = 25 * time.Millisecond
			}
		}
	}
}

func terminateAdopted() error {
	tasks, err := filepath.Glob("/proc/self/task/*/children")
	if err != nil {
		return err
	}
	for _, task := range tasks {
		raw, err := os.ReadFile(task)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, value := range strings.Fields(string(raw)) {
			pid, err := strconv.Atoi(value)
			if err != nil {
				return err
			}
			fd, err := unix.PidfdOpen(pid, 0)
			if errors.Is(err, unix.ESRCH) {
				continue
			}
			if err != nil {
				return fmt.Errorf("retain adopted child: %w", err)
			}
			err = terminateChild(fd, pid)
			_ = unix.Close(fd)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func terminateChild(fd, pid int) error {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	parent := ""
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "PPid:") {
			parent = strings.TrimSpace(strings.TrimPrefix(line, "PPid:"))
			break
		}
	}
	if parent != strconv.Itoa(os.Getpid()) {
		return errors.New("adopted child ownership changed; no signal sent")
	}
	err = unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	return err
}
