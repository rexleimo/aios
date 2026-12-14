package supervisor_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

type identity struct {
	fd, pid  int
	creation string
}

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
func retain(pid int) (*identity, error) {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	fields := strings.Fields(string(raw[strings.LastIndexByte(string(raw), ')')+1:]))
	return &identity{fd, pid, fields[19]}, nil
}
func (i *identity) Close() error { return unix.Close(i.fd) }
func (i *identity) Ended() (bool, error) {
	fds := []unix.PollFd{{Fd: int32(i.fd), Events: unix.POLLIN}}
	_, err := unix.Poll(fds, 0)
	// 信号打断 poll 时还没有读到进程状态，只重做这次非阻塞查询。
	for errors.Is(err, unix.EINTR) {
		_, err = unix.Poll(fds, 0)
	}
	if err != nil {
		return false, err
	}
	if fds[0].Revents&unix.POLLIN == 0 {
		return false, nil
	}
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", i.pid))
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	fields := strings.Fields(string(raw[strings.LastIndexByte(string(raw), ')')+1:]))
	if fields[19] != i.creation {
		return true, nil
	}
	return false, fmt.Errorf("same retained identity remains in /proc (state %s); zombie is not joined", fields[0])
}
