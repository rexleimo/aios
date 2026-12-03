//go:build !windows

package process

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process/supervisor"
)

const workerArg = "--process-worker"

func start(ctx context.Context, spec Spec, frame []byte, stdout, stderr io.Writer, owner *ownerBarrier) (*exec.Cmd, func(), error) {
	owner.startup = vacantStartup()
	if spec.WindowsCommandLine != "" {
		return nil, nil, errors.New("Windows command line requires Windows")
	}
	if !supervisor.Supported {
		if owner.proofRequired {
			return nil, nil, errors.New("joined process supervision unavailable on this platform")
		}
		return startLegacyPOSIX(ctx, spec, stdout, stderr)
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, nil, startError(err)
	}
	statusRead, statusWrite, err := os.Pipe()
	if err != nil {
		return nil, nil, fmt.Errorf("create process startup pipe: %w", err)
	}
	defer statusWrite.Close()
	controlRead, controlWrite, err := os.Pipe()
	if err != nil {
		owner.startup.CleanupError = errors.Join(statusRead.Close(), statusWrite.Close())
		return nil, nil, errors.Join(fmt.Errorf("create process control pipe: %w", err), owner.startup.CleanupError)
	}
	defer controlRead.Close()
	cmd := exec.CommandContext(ctx, executable, workerArg)
	cmd.ExtraFiles = []*os.File{statusWrite, controlRead}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var cancelOnce sync.Once
	var cancelErr error
	cancel := func() { cancelOnce.Do(func() { cancelErr = controlWrite.Close() }) }
	cmd.Cancel = func() error { cancel(); return nil }
	cmd.WaitDelay = 8 * time.Second
	gate, err := cmd.StdinPipe()
	if err != nil {
		owner.startup.CleanupError = errors.Join(statusRead.Close(), statusWrite.Close(), controlRead.Close(), controlWrite.Close())
		return nil, nil, errors.Join(fmt.Errorf("create process input pipe: %w", err), owner.startup.CleanupError)
	}
	owner.startupAttempted = true
	if err := cmd.Start(); err != nil {
		owner.startup.CleanupError = errors.Join(gate.Close(), statusRead.Close(), statusWrite.Close(), controlRead.Close(), controlWrite.Close())
		return nil, nil, errors.Join(startError(err), owner.startup.CleanupError)
	}
	owner.startupCreated = true
	// 已创建真实 worker；旧协议若没有 descendant join 报告，只能发布未知清理事实。
	owner.startup = &Termination{State: "unprovable", ChildExit: -1, CleanupError: errors.New("startup worker did not publish descendant settlement")}
	if releaseErr := errors.Join(statusWrite.Close(), controlRead.Close()); releaseErr != nil {
		cancel()
		closeErr := errors.Join(gate.Close(), statusRead.Close(), cancelErr)
		waitErr := cmd.Wait()
		owner.startup.CleanupError = errors.Join(owner.startup.CleanupError, releaseErr, closeErr)
		return nil, nil, errors.Join(releaseErr, closeErr, waitErr)
	}
	observation, err := supervisor.Open(cmd.Process.Pid)
	if err != nil {
		cancel()
		closeErr := errors.Join(gate.Close(), statusRead.Close(), cancelErr)
		waitErr := cmd.Wait()
		owner.startup.CleanupError = errors.Join(owner.startup.CleanupError, closeErr)
		return nil, nil, errors.Join(fmt.Errorf("retain process supervisor: %w", err), waitErr, closeErr)
	}
	go func() {
		defer close(owner.inputDone)
		defer gate.Close()
		if spec.streaming {
			defer spec.stream.Close()
		}
		if _, owner.inputCopyErr = gate.Write(frame); owner.inputCopyErr == nil {
			if spec.streaming {
				_, owner.inputCopyErr = io.Copy(gate, spec.stream)
			} else if len(spec.Input) > 0 {
				_, owner.inputCopyErr = gate.Write(spec.Input)
			}
		}
	}()
	startup := bufio.NewReader(statusRead)
	status, err := startup.ReadString('\n')
	if err != nil || status != "ok\n" {
		cancel()
		gateErr := gate.Close()
		if errors.Is(gateErr, os.ErrClosed) {
			gateErr = nil // The input copier can own the first close.
		}
		inputErr := joinInput(spec, owner.inputDone)
		waitErr := cmd.Wait()
		closeErr := errors.Join(observation.Close(), statusRead.Close(), cancelErr, gateErr)
		owner.startup.InputJoined = inputErr == nil
		owner.startup.ReadersJoined = cmd.ProcessState != nil && !errors.Is(waitErr, exec.ErrWaitDelay)
		if cmd.ProcessState != nil {
			owner.startup.ChildExit = cmd.ProcessState.ExitCode()
		}
		owner.startup.CleanupError = errors.Join(owner.startup.CleanupError, inputErr, closeErr)
		var copyErr error
		if inputErr == nil {
			copyErr = owner.inputCopyErr
		}
		if ctx.Err() != nil {
			return nil, nil, errors.Join(ctx.Err(), inputErr, waitErr, closeErr, copyErr)
		}
		if strings.HasPrefix(status, "error: ") && strings.HasSuffix(status, "\n") && len(status) <= 4096 {
			// Only the worker owns this pipe and it reports "error" only
			// before starting a target. An unexplained EOF remains unprovable.
			if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 1 {
				proof := vacantStartup()
				proof.InputJoined = owner.startup.InputJoined
				proof.ReadersJoined = owner.startup.ReadersJoined
				proof.CleanupError = errors.Join(inputErr, closeErr)
				owner.startup = proof
			}
			return nil, nil, errors.Join(errors.New(strings.TrimSpace(status[7:])), inputErr, waitErr, closeErr, copyErr)
		}
		return nil, nil, errors.Join(errors.New("process worker failed before startup"), err, inputErr, waitErr, closeErr, copyErr)
	}
	reportDone := make(chan struct{})
	var report string
	var reportErr error
	go func() {
		defer close(reportDone)
		defer func() { reportErr = errors.Join(reportErr, statusRead.Close()) }()
		raw, err := io.ReadAll(io.LimitReader(startup, 4097))
		report, reportErr = string(raw), err
	}()
	watchDone := make(chan struct{})
	var observedErr error
	go func() {
		defer close(watchDone)
		defer func() { observedErr = errors.Join(observedErr, observation.Close()) }()
		observedErr = observation.Wait()
		_ = gate.Close()
		if spec.stream != nil {
			_ = spec.stream.Close()
		}
	}()
	var once sync.Once
	var gone bool
	var settleErr error
	owner.settle = func() (bool, error) {
		once.Do(func() {
			cancel()
			select {
			case <-watchDone:
			case <-time.After(7 * time.Second):
				settleErr = errors.New("process supervisor did not terminate")
				return
			}
			inputErr := joinInput(spec, owner.inputDone)
			owner.inputJoined = inputErr == nil
			select {
			case <-reportDone:
			case <-time.After(time.Second):
				settleErr = errors.New("process supervisor report did not join")
				return
			}
			settleErr = errors.Join(observedErr, reportErr, inputErr, cancelErr)
			if report != "joined\n" {
				settleErr = errors.Join(settleErr, fmt.Errorf("process supervisor did not prove descendant join: %s", strings.TrimSpace(report)))
			}
			gone = settleErr == nil
		})
		return gone, settleErr
	}
	if ctx.Err() != nil {
		gone, joinErr := owner.settle()
		waitErr := cmd.Wait()
		owner.startup = &Termination{State: "startup-failed-clean", ChildExit: -1, OwnedTreeGone: gone, InputJoined: owner.inputJoined, ReadersJoined: cmd.ProcessState != nil && !errors.Is(waitErr, exec.ErrWaitDelay), CleanupError: joinErr}
		if cmd.ProcessState != nil {
			owner.startup.ChildExit = cmd.ProcessState.ExitCode()
		}
		cause := errors.Join(ctx.Err(), joinErr, waitErr)
		if owner.inputJoined {
			cause = errors.Join(cause, owner.inputCopyErr)
		}
		return nil, nil, cause
	}
	return cmd, func() { _, _ = owner.settle() }, nil
}

// Preserve the original Start/StartStream transport on other POSIX hosts.
// It supplies no lifetime proof; StartOwned fails closed before spawning there.
func startLegacyPOSIX(ctx context.Context, spec Spec, stdout, stderr io.Writer) (*exec.Cmd, func(), error) {
	cmd := exec.CommandContext(ctx, spec.Path, spec.Args...)
	cmd.Dir, cmd.Env = spec.Cwd, spec.Env
	cmd.Stdin = bytes.NewReader(spec.Input)
	var input io.WriteCloser
	if spec.streaming {
		cmd.Stdin = nil
		var err error
		input, err = cmd.StdinPipe()
		if err != nil {
			return nil, nil, fmt.Errorf("create process streaming pipe: %w", err)
		}
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 2 * time.Second
	kill := func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.Cancel = kill
	if err := cmd.Start(); err != nil {
		if input != nil {
			input.Close()
		}
		return nil, nil, startError(err)
	}
	if input != nil {
		go func() { defer spec.stream.Close(); defer input.Close(); _, _ = io.Copy(input, spec.stream) }()
	}
	var once sync.Once
	return cmd, func() { once.Do(func() { _ = kill() }) }, nil
}

func Worker() bool {
	if len(os.Args) < 2 || os.Args[1] != workerArg {
		return false
	}
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "invalid process supervisor startup")
		os.Exit(1)
	}
	// The startup and control descriptors belong to the supervisor, never
	// to the target process whose lifetime the supervisor must prove.
	syscall.CloseOnExec(3)
	syscall.CloseOnExec(4)
	status := os.NewFile(3, "process-startup")
	control, err := supervisor.Pipe(4)
	if err != nil {
		_, _ = fmt.Fprintf(status, "error: process control pipe: %s\n", err)
		os.Exit(1)
	}
	input, err := supervisor.Pipe(0)
	if err != nil {
		_, _ = fmt.Fprintf(status, "error: process input pipe: %s\n", err)
		os.Exit(1)
	}
	code := runSupervisor(input, status, control)
	if code < 0 {
		_ = syscall.Kill(os.Getpid(), syscall.Signal(-code))
		time.Sleep(time.Second)
		code = 128 - code
	}
	os.Exit(code)
	return true
}

type supervisorInput struct{ io.Reader }

func (r supervisorInput) Read(buf []byte) (int, error) {
	n, err := r.Reader.Read(buf)
	// Join closes the private input after the target exits to release the
	// copier. This is an ordinary end of input even if the copier was reading.
	if errors.Is(err, os.ErrClosed) {
		err = io.EOF
	}
	return n, err
}

func runSupervisor(input io.ReadCloser, status io.WriteCloser, control io.ReadCloser) int {
	defer status.Close()
	defer control.Close()
	fail := func(err error) int { _, _ = fmt.Fprintf(status, "error: %s\n", err); return 1 }
	if err := supervisor.Enable(); err != nil {
		return fail(err)
	}
	reader := bufio.NewReaderSize(input, 64*1024)
	spec, err := readMetadata(reader)
	if err != nil {
		return fail(err)
	}
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir, cmd.Env = spec.Cwd, spec.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = &boundedInput{reader: supervisorInput{reader}, remaining: inputLimit}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	var stream io.WriteCloser
	var inputDone, outputDone chan struct{}
	var outputRead, outputWrite *os.File
	if spec.streaming {
		cmd.Stdin = nil
		stream, err = cmd.StdinPipe()
		if err != nil {
			return fail(fmt.Errorf("create process streaming pipe: %w", err))
		}
		outputRead, outputWrite, err = os.Pipe()
		if err != nil {
			stream.Close()
			return fail(fmt.Errorf("create process streaming output: %w", err))
		}
		defer outputRead.Close()
		defer outputWrite.Close()
		cmd.Stdout = outputWrite
		inputDone = make(chan struct{})
		outputDone = make(chan struct{})
	}
	if err := cmd.Start(); err != nil {
		if stream != nil {
			stream.Close()
		}
		return fail(startError(err))
	}
	if stream != nil {
		go func() {
			defer close(inputDone)
			defer stream.Close()
			defer input.Close()
			_, _ = io.Copy(stream, reader)
		}()
		outputWrite.Close()
		go func() {
			defer close(outputDone)
			defer outputRead.Close()
			defer os.Stdout.Close()
			_, _ = io.Copy(os.Stdout, outputRead)
		}()
	}
	stop := make(chan struct{})
	controlDone := make(chan struct{})
	go func() { defer close(controlDone); var one [1]byte; _, _ = control.Read(one[:]); close(stop) }()
	if _, err := io.WriteString(status, "ok\n"); err != nil {
		control.Close()
	}
	waitErr, joinErr := supervisor.Join(cmd, stop, func() { _ = input.Close() })
	control.Close()
	<-controlDone
	for _, done := range []chan struct{}{inputDone, outputDone} {
		if done != nil {
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				joinErr = errors.Join(joinErr, errors.New("process worker copier did not join"))
			}
		}
	}
	if joinErr != nil {
		_, _ = fmt.Fprintf(status, "unjoined: %s\n", joinErr)
		fmt.Fprintln(os.Stderr, "process descendant join failed:", joinErr)
		return 1
	}
	_, _ = io.WriteString(status, "joined\n")
	if waitErr == nil {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(waitErr, &exit) {
		if state, ok := exit.Sys().(syscall.WaitStatus); ok && state.Signaled() {
			return -int(state.Signal())
		}
		return exit.ExitCode()
	}
	if errors.Is(waitErr, errInputTooLarge) {
		fmt.Fprintln(os.Stderr, errInputTooLarge)
	} else {
		fmt.Fprintln(os.Stderr, "process wait failed")
	}
	return 1
}
