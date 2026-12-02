package planio_test

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

type identity struct {
	kq, pid int
	exited  bool
}

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func retain(pid int) (*identity, error) {
	kq, err := unix.Kqueue()
	if err != nil {
		return nil, err
	}
	ev := []unix.Kevent_t{{
		Ident:  uint64(pid),
		Filter: unix.EVFILT_PROC,
		Flags:  unix.EV_ADD | unix.EV_ONESHOT,
		Fflags: unix.NOTE_EXIT,
	}}
	if _, err := unix.Kevent(kq, ev, nil, nil); err != nil {
		_ = unix.Close(kq)
		return nil, err
	}
	return &identity{kq: kq, pid: pid}, nil
}

func (i *identity) Close() error { return unix.Close(i.kq) }

func (i *identity) Ended() (bool, error) {
	if i.exited {
		return true, nil
	}
	out := make([]unix.Kevent_t, 1)
	ts := unix.Timespec{}
	n, err := unix.Kevent(i.kq, nil, out, &ts)
	if err != nil {
		if errors.Is(err, unix.EINTR) {
			return false, nil
		}
		return false, err
	}
	if n > 0 && out[0].Fflags&unix.NOTE_EXIT != 0 {
		i.exited = true
		return true, nil
	}
	if err := syscall.Kill(i.pid, 0); errors.Is(err, syscall.ESRCH) {
		i.exited = true
		return true, nil
	}
	return false, nil
}
