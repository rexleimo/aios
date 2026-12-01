package clients

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Capture struct {
	Directory, Nonce, Collection string
	// Set before calling the process owner, never inferred from an error string.
	// A failed launch attempt needs owner-supplied settlement proof; nil run is
	// insufficient authority to discard its capture or declare replay safe.
	LaunchAttempted bool
	Proof           process.Termination
	once            sync.Once
	closeErr        error
}

func (c *Capture) Close() error {
	if c.Collection == "start-error" && c.LaunchAttempted {
		return errors.New("capture retained: launch-attempt settlement proof unavailable")
	}
	if c.Collection == "collection-error" || c.Collection == "unprovable" || c.Collection != "start-error" && (c.Proof.State == "unprovable" || c.Proof.CleanupError != nil || !c.Proof.OwnedTreeGone || !c.Proof.InputJoined || !c.Proof.ReadersJoined) {
		return errors.New("capture retained: owned process cleanup unproven")
	}
	c.once.Do(func() {
		raw, err := os.ReadFile(filepath.Join(c.Directory, "owner.json"))
		if err != nil {
			c.closeErr = err
			return
		}
		var marker struct{ Nonce string }
		if json.Unmarshal(raw, &marker) != nil || marker.Nonce != c.Nonce {
			c.closeErr = errors.New("capture ownership mismatch")
			return
		}
		c.closeErr = os.RemoveAll(c.Directory)
	})
	return c.closeErr
}

type NativeProcess struct{}

type StartupError struct {
	Capture *Capture
	Cause   error
}

func (e *StartupError) Error() string { return e.Cause.Error() }
func (e *StartupError) Unwrap() error { return e.Cause }

type captureBudget struct {
	mu       sync.Mutex
	bytes    int
	limit    int64
	overflow bool
	cancel   context.CancelFunc
}
type captureWriter struct {
	file   *os.File
	budget *captureBudget
}

func (w captureWriter) Write(raw []byte) (int, error) {
	w.budget.mu.Lock()
	defer w.budget.mu.Unlock()
	length := len(raw)
	if w.budget.limit < 0 {
		n, e := w.file.Write(raw)
		w.budget.bytes += n
		return n, e
	}
	remaining := int(w.budget.limit) - w.budget.bytes
	if remaining < 0 {
		remaining = 0
	}
	selected := raw
	if len(selected) > remaining {
		selected = selected[:remaining]
		w.budget.overflow = true
	}
	_, err := w.file.Write(selected)
	w.budget.bytes += len(selected)
	if w.budget.overflow {
		w.budget.cancel()
	}
	return length, err
}
func (NativeProcess) Capture(parent context.Context, in Invocation) (Result, error) {
	spec, err := Resolve(in)
	if err != nil {
		// Source commandExists failure surfaces as a shell-like 127 before spawn.
		return Result{ExitCode: 127, StartFailure: &StartFailure{Kind: "lookup", Code: "ENOENT", Message: "executable unavailable"}}, nil
	}
	cap, stdout, stderr, err := newCapture()
	if err != nil {
		return Result{}, err
	}
	directory := cap.Directory
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	limit := in.MaxCaptureBytes
	if limit == 0 {
		limit = 1024 * 1024
	}
	budget := &captureBudget{cancel: cancel, limit: limit}
	var input io.ReadCloser
	if in.Input != nil {
		input = io.NopCloser(strings.NewReader(text16.UTF8(*in.Input)))
	}
	cap.LaunchAttempted = true
	run, startErr := process.StartOwned(ctx, spec, input, captureWriter{stdout, budget}, captureWriter{stderr, budget})
	code := 1
	var workErr, ownedCloseErr error
	if startErr == nil {
		cap.Collection = "complete"
		proof, waitErr := run.Wait()
		workErr, ownedCloseErr = waitErr, run.Close()
		cap.Proof = proof
		code = proof.ChildExit
		if code < 0 {
			code = 1
		}
		if waitErr != nil && code == 0 {
			code = 1
		}
		if proof.State == "unprovable" || proof.CleanupError != nil || !proof.OwnedTreeGone || !proof.InputJoined || !proof.ReadersJoined {
			startErr = errors.New("owned provider resources not joined")
		}
		// Canonical Close returns the identical Wait error when its additional
		// input join succeeds. Preserve nonzero work status separately; only an
		// additional Close error is a resource-settlement failure.
		if ownedCloseErr != waitErr {
			startErr = errors.Join(startErr, ownedCloseErr)
		}
	}
	closeErr := errors.Join(stdout.Close(), stderr.Close())
	out, outErr := os.ReadFile(filepath.Join(directory, "stdout"))
	diagnostic, diagErr := os.ReadFile(filepath.Join(directory, "stderr"))
	collectionErr := errors.Join(closeErr, outErr, diagErr)
	if collectionErr != nil {
		cap.Collection = "collection-error"
		code = 1
	}
	if budget.overflow {
		cap.Collection = "source-buffer-overflow"
		code = 1
	}
	if startErr != nil {
		cap.Collection = "start-error"
		if run != nil {
			cap.Collection = "unprovable"
		}
	}
	metadata := map[string]any{"kind": "aios.execution-capture.v1", "nonce": cap.Nonce, "collection": cap.Collection, "stdoutBytes": len(out), "stderrBytes": len(diagnostic), "stdoutSHA256": digest(out), "stderrSHA256": digest(diagnostic), "termination": cap.Proof, "workError": fmt.Sprint(workErr), "originalCloseError": fmt.Sprint(ownedCloseErr)}
	encoded, _ := json.Marshal(metadata)
	if err := os.WriteFile(filepath.Join(directory, "capture.json"), encoded, 0600); err != nil {
		collectionErr = errors.Join(collectionErr, err)
		cap.Collection = "collection-error"
		code = 1
	}
	result := Result{Output: text16.DecodeUTF8(append(append([]byte{}, out...), diagnostic...)), ProtocolOutput: text16.DecodeUTF8(out), Diagnostics: text16.DecodeUTF8(diagnostic), ExitCode: code, Capture: cap}
	if parent.Err() != nil {
		cap.Collection = "cancelled"
		return result, parent.Err()
	}
	if startErr != nil && run != nil {
		return result, startErr
	}
	if startErr != nil {
		return result, &StartupError{Capture: cap, Cause: startErr}
	}
	if collectionErr != nil {
		return result, collectionErr
	}
	return result, nil
}
func digest(raw []byte) string { value := sha256.Sum256(raw); return hex.EncodeToString(value[:]) }

func newCapture() (*Capture, *os.File, *os.File, error) {
	directory, err := os.MkdirTemp("", "aios-execution-capture-")
	if err != nil {
		return nil, nil, nil, err
	}
	nonceBytes := make([]byte, 24)
	if _, err = rand.Read(nonceBytes); err != nil {
		_ = os.RemoveAll(directory)
		return nil, nil, nil, err
	}
	cap := &Capture{Directory: directory, Nonce: hex.EncodeToString(nonceBytes), Collection: "start-error"}
	marker, _ := json.Marshal(map[string]string{"Nonce": cap.Nonce})
	if err = os.WriteFile(filepath.Join(directory, "owner.json"), marker, 0600); err != nil {
		_ = os.RemoveAll(directory)
		return nil, nil, nil, err
	}
	stdout, err := os.OpenFile(filepath.Join(directory, "stdout"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		_ = cap.Close()
		return nil, nil, nil, err
	}
	stderr, err := os.OpenFile(filepath.Join(directory, "stderr"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		_ = stdout.Close()
		_ = cap.Close()
		return nil, nil, nil, err
	}
	return cap, stdout, stderr, nil
}
