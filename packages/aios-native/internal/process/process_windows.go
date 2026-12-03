package process

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process/supervisor"
	"golang.org/x/sys/windows"
)

const workerArg = "--process-worker"

func newProcessJob(spec Spec) (*supervisor.Job, error) {
	if spec.WindowsObserveAtJoin {
		return supervisor.NewJobWithDeferredDescendantObservation()
	}
	return supervisor.NewJob()
}

func start(ctx context.Context, spec Spec, _ []byte, stdout, stderr io.Writer, owner *ownerBarrier) (*exec.Cmd, func(), error) {
	return startWindows(ctx, spec, stdout, stderr, owner, (*supervisor.Job).ResumeTarget)
}

func startWindows(ctx context.Context, spec Spec, stdout, stderr io.Writer, owner *ownerBarrier, resume func(*supervisor.Job, int) error) (*exec.Cmd, func(), error) {
	job, err := newProcessJob(spec)
	if err != nil {
		return nil, nil, err
	}
	// A suspended target cannot run user code before the canonical Job owns it.
	// Waiting this actual target also keeps ChildExit independent of cleanup.
	cmd := exec.CommandContext(ctx, spec.Path, spec.Args...)
	cmd.Dir, cmd.Env = spec.Cwd, spec.Env
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true, CmdLine: spec.WindowsCommandLine, CreationFlags: windows.CREATE_SUSPENDED,
	}
	cmd.WaitDelay = 2 * time.Second
	cmd.Cancel = func() error {
		err := job.Terminate()
		// Cancellation may precede assignment. Only this original Process is
		// signaled outside the Job; it is still suspended and cannot have forked.
		killed := cmd.Process.Kill()
		if err != nil {
			if errors.Is(killed, os.ErrProcessDone) {
				killed = nil
			}
			return errors.Join(err, killed)
		}
		return nil
	}
	gate, err := cmd.StdinPipe()
	if err != nil {
		job.Close()
		owner.startup = vacantStartup()
		owner.startup.CleanupError = job.CloseError()
		owner.startup.OwnedTreeGone = job.CloseError() == nil
		return nil, nil, errors.Join(fmt.Errorf("create process input pipe: %w", err), job.CloseError())
	}
	var gateOnce sync.Once
	var gateErr error
	closeGate := func() error {
		gateOnce.Do(func() {
			gateErr = gate.Close()
			// exec.Start 的失败出口已关闭它拥有的 pipe；重复 Close 的已关闭状态不是原生关闭失败。
			if errors.Is(gateErr, os.ErrClosed) {
				gateErr = nil
			}
		})
		return gateErr
	}
	owner.startupAttempted = true
	if err := cmd.Start(); err != nil {
		pipeErr := closeGate()
		job.Close()
		// Go1.25 exec.Start returns a creation error before transferring a process;
		// this is the OS/exec atomic refusal boundary, not a nil-Cmd inference.
		owner.startup = vacantStartup()
		owner.startup.CleanupError = errors.Join(pipeErr, job.CloseError())
		owner.startup.OwnedTreeGone = job.CloseError() == nil
		return nil, nil, errors.Join(startError(err), owner.startup.CleanupError)
	}
	owner.startupCreated = true
	var retained windows.Handle
	defer func() {
		if retained != 0 {
			_ = windows.CloseHandle(retained)
		}
	}()
	var settle func() (bool, error)
	assigned := false
	fail := func(err error) (*exec.Cmd, func(), error) {
		var cleanupErr error
		var gone bool
		if settle != nil {
			gone, cleanupErr = settle()
		} else {
			cleanupErr = job.Terminate()
			var killErr error
			// 完成 Assign/Resume 后由原 Job 终止；仅未获 assignment 的原始 suspended target 需单独终止。
			if !assigned {
				killErr = cmd.Process.Kill()
			}
			if errors.Is(killErr, os.ErrProcessDone) {
				killErr = nil
			}
			gone = cleanupErr == nil && killErr == nil
			cleanupErr = errors.Join(cleanupErr, closeGate(), killErr)
			if spec.stream != nil {
				cleanupErr = errors.Join(cleanupErr, spec.stream.Close())
			}
			// No input copier was launched on this startup path.
			close(owner.inputDone)
			owner.inputJoined = true
			job.Close()
			cleanupErr = errors.Join(cleanupErr, job.CloseError())
			gone = gone && job.CloseError() == nil
		}
		waitErr := cmd.Wait()
		readersJoined := cmd.ProcessState != nil && !errors.Is(waitErr, exec.ErrWaitDelay)
		if !readersJoined {
			cleanupErr = errors.Join(cleanupErr, errors.New("failed startup wait/readers not proven"))
		}
		if retained != 0 {
			state, waitErr := windows.WaitForSingleObject(retained, 0)
			if waitErr != nil || state != windows.WAIT_OBJECT_0 {
				gone = false
				cleanupErr = errors.Join(cleanupErr, waitErr, errors.New("failed startup target did not signal termination"))
			}
			closeErr := windows.CloseHandle(retained)
			gone = gone && closeErr == nil
			cleanupErr = errors.Join(cleanupErr, closeErr)
			retained = 0
		}
		cleanupErr = errors.Join(cleanupErr, closeGate())
		owner.startup = &Termination{State: "startup-failed-clean", ChildExit: -1, CleanupError: cleanupErr, ReadersJoined: readersJoined, InputJoined: owner.inputJoined, OwnedTreeGone: gone && cmd.ProcessState != nil, JobProof: job.Proof()}
		if cmd.ProcessState != nil {
			owner.startup.ChildExit = cmd.ProcessState.ExitCode()
		}
		if ctx.Err() != nil {
			err = errors.Join(ctx.Err(), err)
		}
		if owner.inputJoined {
			err = errors.Join(err, owner.inputCopyErr)
		}
		return nil, nil, errors.Join(err, waitErr, cleanupErr)
	}
	retained, err = windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
	if err != nil {
		return fail(fmt.Errorf("retain suspended process target: %w", err))
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := resume(job, cmd.Process.Pid); err != nil {
		return fail(err)
	}
	assigned = true
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	var once sync.Once
	var joined bool
	var joinErr error
	finish := func() {
		once.Do(func() {
			joinErr = job.Join()
			_ = closeGate()
			inputErr := joinInput(spec, owner.inputDone)
			owner.inputJoined = inputErr == nil
			joinErr = errors.Join(joinErr, inputErr)
			job.Close()
			joinErr = errors.Join(joinErr, job.CloseError())
			joined = joinErr == nil
		})
	}
	watchDone := make(chan struct{})
	var watchErr error
	settle = func() (bool, error) {
		finish()
		<-watchDone
		return joined && watchErr == nil, errors.Join(joinErr, watchErr)
	}
	owner.settle = settle
	owner.jobProof = job.Proof
	// Windows no longer needs a Go proxy or metadata relay. The public Start
	// path still validates metadata limits before reaching this function.
	// Keep input independently joinable, including an uncooperative reader.
	go func() {
		defer close(owner.inputDone)
		defer closeGate()
		if spec.streaming {
			defer spec.stream.Close()
		}
		if spec.streaming {
			_, owner.inputCopyErr = io.Copy(gate, spec.stream)
		} else {
			_, owner.inputCopyErr = gate.Write(spec.Input)
		}
	}()
	originalTarget := retained
	retained = 0 // The original wait goroutine now owns this exact handle.
	go func() {
		defer close(watchDone)
		defer func() { watchErr = errors.Join(watchErr, windows.CloseHandle(originalTarget)) }()
		state, err := windows.WaitForSingleObject(originalTarget, windows.INFINITE)
		if err != nil || state != windows.WAIT_OBJECT_0 {
			watchErr = errors.Join(err, errors.New("process target wait did not prove termination"))
		}
		finish()
	}()
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	return cmd, func() { _, _ = settle() }, nil
}

// Worker preserves the explicit legacy startup dispatch. Normal Windows Start
// now owns its suspended target directly and does not launch this proxy.
func Worker() bool {
	if len(os.Args) < 2 || os.Args[1] != workerArg {
		return false
	}
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "invalid process worker startup handle")
		os.Exit(1)
	}
	handle, err := strconv.ParseUint(os.Args[2], 10, 64)
	if err != nil || handle == 0 {
		fmt.Fprintln(os.Stderr, "invalid process worker startup handle")
		os.Exit(1)
	}
	os.Exit(runWorker(os.Stdin, os.NewFile(uintptr(handle), "process-startup")))
	return true
}

func runWorker(input io.Reader, status io.WriteCloser) int {
	fail := func(err error) int { _, _ = fmt.Fprintf(status, "error: %s\n", err); _ = status.Close(); return 1 }
	reader := bufio.NewReaderSize(input, 64*1024)
	spec, err := readMetadata(reader)
	if err != nil {
		return fail(err)
	}
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir, cmd.Env = spec.Cwd, spec.Env
	cmd.Stdin = &boundedInput{reader: reader, remaining: inputLimit}
	var streamingInput io.WriteCloser
	if spec.streaming {
		cmd.Stdin = nil
		streamingInput, err = cmd.StdinPipe()
		if err != nil {
			return fail(fmt.Errorf("create process streaming pipe: %w", err))
		}
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	var inputDone chan struct{}
	if spec.streaming {
		inputDone = make(chan struct{})
	}
	targetJob, err := newProcessJob(spec)
	if err != nil {
		return fail(err)
	}
	defer targetJob.Close()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CmdLine: spec.WindowsCommandLine, CreationFlags: windows.CREATE_SUSPENDED}
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		if streamingInput != nil {
			_ = streamingInput.Close()
		}
		return fail(startError(err))
	}
	if err := targetJob.ResumeTarget(cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fail(err)
	}
	if streamingInput != nil {
		go func() {
			defer close(inputDone)
			defer streamingInput.Close()
			defer func() {
				if closer, ok := input.(io.Closer); ok {
					_ = closer.Close()
				}
			}()
			_, _ = io.Copy(streamingInput, reader)
		}()
	}
	// Targets inherit the host capture handle directly. A terminating worker
	// cannot discard bytes waiting in a private relay pipe or copier buffer.
	_, err = io.WriteString(status, "ok\n")
	_ = status.Close()
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return 1
	}
	err = cmd.Wait()
	if joinErr := targetJob.Join(); joinErr != nil {
		fmt.Fprintln(os.Stderr, "process descendant join failed:", joinErr)
		return 1
	}
	targetJob.Close()
	if closeErr := targetJob.CloseError(); closeErr != nil {
		fmt.Fprintln(os.Stderr, "process descendant close failed:", closeErr)
		return 1
	}
	if closer, ok := input.(io.Closer); ok {
		_ = closer.Close()
	}
	for _, done := range []chan struct{}{inputDone} {
		if done != nil {
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				fmt.Fprintln(os.Stderr, "process worker copier did not join")
				return 1
			}
		}
	}
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	if errors.Is(err, errInputTooLarge) {
		fmt.Fprintln(os.Stderr, errInputTooLarge)
	} else {
		fmt.Fprintln(os.Stderr, "process wait failed")
	}
	return 1
}
