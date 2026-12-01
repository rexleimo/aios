// Package process owns native child process trees and their lifetime.
package process

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process/supervisor"
)

const (
	metadataLimit = 4 * 1024 * 1024
	inputLimit    = 8 * 1024 * 1024
)

var errInputTooLarge = errors.New("process input exceeds 8 MiB limit")

type Spec struct {
	Path  string
	Args  []string
	Cwd   string
	Env   []string
	Input []byte `json:"-"`
	// WindowsCommandLine is reserved for Shell's cmd.exe quoting semantics.
	WindowsCommandLine string
	// WindowsObserveAtJoin lets dedicated verifiers avoid extending historical
	// descendant process-object lifetimes; original Job/held-HANDLE proof remains.
	WindowsObserveAtJoin bool `json:"windowsObserveAtJoin,omitempty"`
	stream               io.ReadCloser
	streaming            bool
}

// Start launches exact argv without a shell. A nil Env inherits the environment;
// a nonnil Env supplies the complete child environment. Input ends at EOF.
// Call Wait, then cleanup, to kill any descendants that outlive the command.
// cleanup is idempotent and may also be used to abort an outstanding command.
func Start(ctx context.Context, spec Spec, stdout, stderr io.Writer) (*exec.Cmd, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	frame, err := metadata(spec)
	if err != nil {
		return nil, nil, err
	}
	return start(ctx, spec, frame, stdout, stderr, &ownerBarrier{inputDone: make(chan struct{})})
}

// Termination describes only resources launched by this handle, never recovered PIDs.
type Termination struct {
	State                                     string
	ChildExit                                 int
	CleanupError                              error
	ReadersJoined, InputJoined, OwnedTreeGone bool
	JobProof                                  *supervisor.JobProof `json:"jobProof,omitempty"`
	// NoLaunch is an owner fact, including an atomic OS refusal after an attempt.
	NoLaunch bool `json:"noLaunch,omitempty"`
}

// StartupError preserves the startup cause and immutable owner settlement.
// A failed work attempt remains failed even when its resources settled cleanly.
type StartupError struct {
	cause     error
	attempted bool
	proof     Termination
}

func (e *StartupError) Error() string { return e.cause.Error() }
func (e *StartupError) Unwrap() error { return e.cause }

// StartupSettlement reports an actual platform exec attempt, then a fresh proof.
// Only never-started/startup-failed-clean with every barrier may authorize cleanup;
// unprovable, missing interface or failed publication must retain caller capture.
func (e *StartupError) StartupSettlement() (attempted bool, proof Termination) {
	proof = e.proof
	proof.JobProof = e.proof.JobProof.Snapshot()
	return e.attempted, proof
}

// 同一个输入可能被退出监视器、copier 和错误出口关闭；首次失败不能被后续 Close 隐藏。
type startupInput struct {
	io.ReadCloser
	once sync.Once
	err  error
}

func (r *startupInput) Close() error {
	r.once.Do(func() { r.err = r.ReadCloser.Close() })
	return r.err
}

func vacantStartup() *Termination {
	return &Termination{State: "never-started", ChildExit: -1, NoLaunch: true, ReadersJoined: true, InputJoined: true, OwnedTreeGone: true}
}

func failedStartup(cause error, owner *ownerBarrier, input io.ReadCloser) error {
	proof := *vacantStartup()
	attempted := false
	if owner != nil {
		attempted = owner.startupAttempted
		if owner.startup != nil {
			proof = *owner.startup
		} else {
			// 分配原生 owner 失败时，不能把未报告的部分清理冒充成功。
			proof = Termination{State: "unprovable", ChildExit: -1, NoLaunch: !owner.startupCreated, CleanupError: cause}
		}
	}
	if input != nil {
		if err := input.Close(); err != nil {
			proof.InputJoined = false
			proof.CleanupError = errors.Join(proof.CleanupError, err)
		}
	}
	if !proof.ReadersJoined || !proof.InputJoined || !proof.OwnedTreeGone || proof.CleanupError != nil {
		proof.State = "unprovable"
	}
	proof.JobProof = proof.JobProof.Snapshot()
	return &StartupError{cause: errors.Join(cause, proof.CleanupError), attempted: attempted, proof: proof}
}

type OwnedRun interface {
	Wait() (Termination, error)
	Cancel(reason string) (Termination, error)
	Close() error
}

type ownerBarrier struct {
	inputDone                        chan struct{}
	settle                           func() (bool, error)
	inputJoined                      bool
	proofRequired                    bool
	jobProof                         func() *supervisor.JobProof
	startupAttempted, startupCreated bool
	startup                          *Termination
	inputCopyErr                     error
}

// Closing the source precedes joining its copier on every exit path, including
// failed startup. A deadline is failure evidence, never a successful join.
func joinInput(spec Spec, done <-chan struct{}) error {
	if spec.stream != nil {
		_ = spec.stream.Close()
	}
	select {
	case <-done:
		return nil
	case <-time.After(5 * time.Second):
		return errors.New("process input copier did not join")
	}
}

type ownedRun struct {
	cancel    context.CancelFunc
	joinInput func() error
	done      chan struct{}
	result    Termination
	err       error
}

// StartOwned uses the same gated worker/group/job as Start and StartStream.
// Completion joins copy goroutines and the owner barrier before releasing proof.
func StartOwned(parent context.Context, spec Spec, input io.ReadCloser, stdout, stderr io.Writer) (OwnedRun, error) {
	if input != nil {
		input = &startupInput{ReadCloser: input}
	}
	if err := parent.Err(); err != nil {
		return nil, failedStartup(err, nil, input)
	}
	if input != nil && len(spec.Input) != 0 {
		return nil, failedStartup(errors.New("process cannot combine finite and streaming input"), nil, input)
	}
	ctx, cancel := context.WithCancel(parent)
	if input != nil {
		spec.stream, spec.streaming = input, true
	}
	frame, err := metadata(spec)
	if err != nil {
		cancel()
		return nil, failedStartup(err, nil, input)
	}
	barrier := &ownerBarrier{inputDone: make(chan struct{}), proofRequired: true}
	cmd, cleanup, err := start(ctx, spec, frame, stdout, stderr, barrier)
	if err != nil {
		cancel()
		return nil, failedStartup(err, barrier, input)
	}
	run := &ownedRun{cancel: cancel, done: make(chan struct{}), joinInput: func() error { return joinInput(spec, barrier.inputDone) }}
	go func() {
		defer close(run.done)
		waitErr := cmd.Wait()
		if input != nil {
			_ = input.Close()
		}
		cleanup()
		gone, settleErr := barrier.settle()
		joined := barrier.inputJoined
		state := "exited-clean"
		if ctx.Err() != nil {
			state = "cancelled-clean"
			if errors.Is(parent.Err(), context.DeadlineExceeded) {
				state = "timed-out-clean"
			}
		}
		readersJoined := !errors.Is(waitErr, exec.ErrWaitDelay)
		if !gone || !joined || !readersJoined || settleErr != nil {
			state = "unprovable"
		}
		run.result = Termination{State: state, ChildExit: cmd.ProcessState.ExitCode(), CleanupError: settleErr, ReadersJoined: readersJoined, InputJoined: joined, OwnedTreeGone: gone}
		if barrier.jobProof != nil {
			run.result.JobProof = barrier.jobProof()
		}
		run.err = waitErr
		if !gone || !joined || !readersJoined || settleErr != nil {
			run.err = errors.Join(waitErr, fmt.Errorf("owned process cleanup unproven: %v", settleErr))
		}
		cancel()
	}()
	return run, nil
}

func (r *ownedRun) Wait() (Termination, error) {
	<-r.done
	result := r.result
	result.JobProof = r.result.JobProof.Snapshot()
	return result, r.err
}
func (r *ownedRun) Cancel(reason string) (Termination, error) { r.cancel(); return r.Wait() }
func (r *ownedRun) Close() error {
	_, err := r.Cancel("close")
	// A failed Wait stays failed. Close may still join a previously blocked
	// source after its owner releases it, without upgrading that old proof.
	if joinErr := r.joinInput(); joinErr != nil {
		return errors.Join(err, joinErr)
	}
	return err
}

// StartStream owns input until cleanup and keeps its lifetime independent of
// finite-command byte limits. Call Wait and cleanup even after an upstream exit.
func StartStream(ctx context.Context, spec Spec, input io.ReadCloser, stdout, stderr io.Writer) (*exec.Cmd, func(), error) {
	if input == nil {
		return nil, nil, errors.New("process streaming input is required")
	}
	if len(spec.Input) != 0 {
		_ = input.Close()
		return nil, nil, errors.New("process cannot combine finite and streaming input")
	}
	spec.stream, spec.streaming = input, true
	cmd, cleanup, err := Start(ctx, spec, stdout, stderr)
	if err != nil {
		_ = input.Close()
		return nil, nil, err
	}
	var once sync.Once
	return cmd, func() { once.Do(func() { _ = input.Close(); cleanup() }) }, nil
}

type workerMetadata struct {
	Spec
	Streaming bool `json:"streamInput,omitempty"`
}

func metadata(spec Spec) ([]byte, error) {
	if spec.WindowsObserveAtJoin && runtime.GOOS != "windows" {
		return nil, errors.New("at-Join Windows observation requires Windows")
	}
	if spec.Path == "" {
		return nil, errors.New("process path is required")
	}
	if len(spec.Input) > inputLimit {
		return nil, errInputTooLarge
	}
	// Bound the allocation before JSON escaping, then enforce the encoded limit.
	size := len(spec.Path) + len(spec.Cwd) + len(spec.WindowsCommandLine)
	for _, values := range [][]string{spec.Args, spec.Env} {
		for _, value := range values {
			if len(value) > metadataLimit || size > metadataLimit-len(value)-3 {
				return nil, errors.New("process metadata exceeds 4 MiB limit")
			}
			size += len(value) + 3
		}
	}
	if size > metadataLimit {
		return nil, errors.New("process metadata exceeds 4 MiB limit")
	}
	frame, err := json.Marshal(workerMetadata{Spec: spec, Streaming: spec.streaming})
	if err != nil {
		return nil, errors.New("encode process metadata failed")
	}
	if len(frame)+1 > metadataLimit {
		return nil, errors.New("process metadata exceeds 4 MiB limit")
	}
	return append(frame, '\n'), nil
}

func readMetadata(reader *bufio.Reader) (Spec, error) {
	var frame []byte
	for {
		part, err := reader.ReadSlice('\n')
		if len(part) > metadataLimit-len(frame) {
			return Spec{}, errors.New("process metadata exceeds 4 MiB limit")
		}
		frame = append(frame, part...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil {
			return Spec{}, errors.New("incomplete process worker metadata")
		}
		break
	}
	var decoded workerMetadata
	if err := json.Unmarshal(frame, &decoded); err != nil {
		return Spec{}, errors.New("invalid process worker metadata")
	}
	spec := decoded.Spec
	spec.streaming = decoded.Streaming
	if _, err := metadata(spec); err != nil {
		return Spec{}, err
	}
	return spec, nil
}

type boundedInput struct {
	reader    io.Reader
	remaining int64
}

func (r *boundedInput) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.remaining == 0 {
		var extra [1]byte
		if n, err := r.reader.Read(extra[:]); n != 0 {
			return 0, errInputTooLarge
		} else {
			return 0, err
		}
	}
	if int64(len(p)) > r.remaining {
		p = p[:r.remaining]
	}
	n, err := r.reader.Read(p)
	r.remaining -= int64(n)
	return n, err
}

// exec and filesystem errors carry executable paths; expose only their cause.
func startError(err error) error {
	for {
		switch value := err.(type) {
		case *exec.Error:
			err = value.Err
		case *os.PathError:
			err = value.Err
		default:
			return fmt.Errorf("start process: %w", err)
		}
	}
}
