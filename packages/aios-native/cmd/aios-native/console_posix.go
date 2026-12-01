//go:build !windows

package main

import (
	"context"
	"io"
	"os"
	"sync"
	"sync/atomic"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/terminal"
	"golang.org/x/sys/unix"
)

func prepareConsoleIO() {}

// main has selected this registry entry and args from the same os.Args.
// Library callers keep their own io.ReadCloser ownership contract.
func runStandaloneCommand(ctx context.Context, selected command, args []string) (err error) {
	if !selected.service {
		return selected.run(ctx, args)
	}
	input := newLazyStdin(os.Stdin)
	defer func() {
		if closeErr := input.Close(); err == nil {
			err = closeErr
		}
	}()
	return commandRegistry(input, os.Stdout)[os.Args[1]].run(ctx, args)
}

type lazyStdin struct {
	source      *os.File
	open        func(*os.File) (io.ReadCloser, error)
	mu          sync.Mutex
	initialized bool
	closed      bool
	inner       io.ReadCloser
	initErr     error
	reads       sync.WaitGroup
	closeOnce   sync.Once
	closeErr    error
}

func newLazyStdin(source *os.File) *lazyStdin {
	return &lazyStdin{source: source, open: newTransportInput}
}

func (input *lazyStdin) Read(buffer []byte) (int, error) {
	input.mu.Lock()
	if input.closed {
		input.mu.Unlock()
		return 0, os.ErrClosed
	}
	if len(buffer) == 0 {
		input.mu.Unlock()
		return 0, nil
	}
	if !input.initialized {
		input.initialized = true
		input.inner, input.initErr = input.open(input.source)
		if input.initErr != nil && input.inner != nil {
			_ = input.inner.Close()
			input.inner = nil
		}
	}
	if input.initErr != nil {
		err := input.initErr
		input.mu.Unlock()
		return 0, err
	}
	inner := input.inner
	// 接纳 Read 与关闭状态共用一把锁，Close 的 Wait 不会越过 Add。
	input.reads.Add(1)
	input.mu.Unlock()
	defer input.reads.Done()
	return inner.Read(buffer)
}

func (input *lazyStdin) Close() error {
	input.closeOnce.Do(func() {
		input.mu.Lock()
		input.closed = true
		inner := input.inner
		input.mu.Unlock()
		// 必须先唤醒底层 Read，再等待已接纳的外层 Read 退场。
		if inner != nil {
			input.closeErr = inner.Close()
		}
		input.reads.Wait()
	})
	return input.closeErr
}

type posixInput struct {
	fd         int
	wakeR      int
	wakeReader *os.File
	wakeWriter *os.File
	socket     bool
	character  bool
	readSize   func(int, int) (int, error)
	closed     atomic.Bool
	readMu     sync.Mutex
	closeOnce  sync.Once
	closeErr   error
}

func newTransportInput(source *os.File) (input io.ReadCloser, err error) {
	control, err := source.SyscallConn()
	if err != nil {
		return nil, err
	}
	fd := -1
	var duplicateErr error
	if err = control.Control(func(original uintptr) {
		fd, duplicateErr = unix.FcntlInt(original, unix.F_DUPFD_CLOEXEC, 0)
	}); err != nil {
		return nil, err
	}
	if duplicateErr != nil {
		return nil, duplicateErr
	}
	defer func() {
		if err != nil {
			_ = unix.Close(fd)
		}
	}()
	var stat unix.Stat_t
	if err = unix.Fstat(fd, &stat); err != nil {
		return nil, err
	}
	wakeReader, wakeWriter, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = wakeReader.Close()
			_ = wakeWriter.Close()
		}
	}()
	wakeControl, err := wakeReader.SyscallConn()
	if err != nil {
		return nil, err
	}
	owned := &posixInput{fd: fd, wakeReader: wakeReader, wakeWriter: wakeWriter,
		socket: stat.Mode&unix.S_IFMT == unix.S_IFSOCK, character: stat.Mode&unix.S_IFMT == unix.S_IFCHR,
		readSize: terminal.ReadSize}
	if err = wakeControl.Control(func(raw uintptr) { owned.wakeR = int(raw) }); err != nil {
		return nil, err
	}
	return owned, nil
}

func (input *posixInput) Read(buffer []byte) (int, error) {
	input.readMu.Lock()
	defer input.readMu.Unlock()
	if input.closed.Load() {
		return 0, os.ErrClosed
	}
	if len(buffer) == 0 {
		return 0, nil
	}
	for {
		fds := []unix.PollFd{{Fd: int32(input.fd), Events: unix.POLLIN}, {Fd: int32(input.wakeR), Events: unix.POLLIN}}
		if _, err := unix.Poll(fds, -1); err != nil {
			if err == unix.EINTR {
				continue
			}
			return 0, err
		}
		if input.closed.Load() || fds[1].Revents != 0 {
			return 0, os.ErrClosed
		}
		if fds[0].Revents == 0 {
			continue
		}
		readBuffer := buffer
		// A hung-up terminal may reject TCGETS with EIO while read still owns
		// the original EOF/data result. Query only a live, ready character input.
		if input.character && len(buffer) > 1 && fds[0].Revents&unix.POLLHUP == 0 {
			for {
				if input.closed.Load() {
					return 0, os.ErrClosed
				}
				size, err := input.readSize(input.fd, len(buffer))
				if err == unix.EINTR {
					continue
				}
				if err != nil {
					// Hangup can race the readiness observation. Only a newly
					// observed POLLHUP permits the original read after EIO.
					if err == unix.EIO {
						probe := []unix.PollFd{{Fd: int32(input.fd), Events: unix.POLLIN}}
						if _, pollErr := unix.Poll(probe, 0); pollErr == nil && probe[0].Revents&unix.POLLHUP != 0 {
							break
						}
					}
					return 0, err
				}
				readBuffer = buffer[:size]
				break
			}
		}
		var n int
		var err error
		if input.socket {
			n, _, err = unix.Recvfrom(input.fd, readBuffer, unix.MSG_DONTWAIT)
		} else {
			// 单一逻辑消费者保证 pipe/PTY 的就绪数据不会被另一个读者抢走。
			// 普通文件保留共享位置、EOF 和正常磁盘 I/O 契约。
			n, err = unix.Read(input.fd, readBuffer)
		}
		if err == unix.EINTR || err == unix.EAGAIN || err == unix.EWOULDBLOCK {
			continue
		}
		if err != nil {
			return 0, err
		}
		if n == 0 {
			return 0, io.EOF
		}
		return n, nil
	}
}

func (input *posixInput) Close() error {
	input.closeOnce.Do(func() {
		input.closed.Store(true)
		_, wakeErr := input.wakeWriter.Write([]byte{1})
		// 先发唤醒，再等待 Read；只在读取退场后关闭自有描述符。
		input.readMu.Lock()
		defer input.readMu.Unlock()
		input.closeErr = unix.Close(input.fd)
		if err := input.wakeReader.Close(); input.closeErr == nil {
			input.closeErr = err
		}
		if err := input.wakeWriter.Close(); input.closeErr == nil {
			input.closeErr = err
		}
		if input.closeErr == nil {
			input.closeErr = wakeErr
		}
	})
	return input.closeErr
}
