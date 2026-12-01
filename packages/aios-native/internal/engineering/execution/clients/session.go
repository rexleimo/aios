package clients

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Session retains the same canonical OwnedRun through duplex IO and settlement.
// Wait is the process barrier; Close additionally joins local reader/writer calls.
type Session struct {
	run                    process.OwnedRun
	capture                *Capture
	input                  *io.PipeWriter
	output                 *io.PipeReader
	cancel                 context.CancelFunc
	done                   chan struct{}
	mu                     sync.Mutex
	ops                    sync.WaitGroup
	closed, eof, opsJoined bool
	proof                  process.Termination
	workErr, closeErr      error
	once                   sync.Once
}
type SessionStatus struct {
	Directory, Nonce                 string
	Process                          process.Termination
	CallerEOF, LocalIOJoined, Closed bool
	WorkError                        string
}

func (NativeProcess) OpenSession(parent context.Context, in Invocation) (*Session, error) {
	if e := parent.Err(); e != nil {
		return nil, e
	}
	if in.Input != nil {
		return nil, errors.New("managed duplex input must be written through its session")
	}
	spec, e := Resolve(in)
	if e != nil {
		return nil, e
	}
	capture, out, errout, e := newCapture()
	if e != nil {
		return nil, e
	}
	reader, writer := io.Pipe()
	outputReader, outputWriter := io.Pipe()
	ctx, cancel := context.WithCancel(parent)
	capture.LaunchAttempted = true
	run, e := process.StartOwned(ctx, spec, reader, io.MultiWriter(out, outputWriter), errout)
	if e != nil {
		cancel()
		_ = reader.Close()
		_ = writer.Close()
		_ = outputReader.Close()
		_ = outputWriter.Close()
		_ = out.Close()
		_ = errout.Close()
		// Preserve this attempt's capture. The process API currently returns no
		// typed startup settlement proof; nil run must never authorize removal.
		return nil, &StartupError{Capture: capture, Cause: e}
	}
	capture.Collection = "streaming"
	s := &Session{run: run, capture: capture, input: writer, output: outputReader, cancel: cancel, done: make(chan struct{})}
	runDone, watcherDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watcherDone)
		select {
		case <-ctx.Done():
			_ = writer.Close()
			_ = outputReader.Close()
		case <-runDone:
		}
	}()
	go func() {
		proof, waitErr := run.Wait()
		_ = outputWriter.Close()
		_ = writer.Close()
		flushErr := errors.Join(out.Sync(), errout.Sync(), out.Close(), errout.Close())
		close(runDone)
		<-watcherDone
		s.proof = proof
		s.workErr = errors.Join(waitErr, flushErr)
		capture.Proof = proof
		capture.Collection = "complete"
		if proof.State == "unprovable" || !proof.OwnedTreeGone || !proof.InputJoined || !proof.ReadersJoined {
			capture.Collection = "unprovable"
		}
		if flushErr != nil {
			capture.Collection = "collection-error"
		}
		close(s.done)
	}()
	return s, nil
}
func (s *Session) enter() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.ops.Add(1)
	return true
}
func (s *Session) Read(p []byte) (int, error) {
	if !s.enter() {
		return 0, io.ErrClosedPipe
	}
	defer s.ops.Done()
	n, e := s.output.Read(p)
	if e == io.EOF {
		s.mu.Lock()
		s.eof = true
		s.mu.Unlock()
	}
	return n, e
}
func (s *Session) Write(p []byte) (int, error) {
	if !s.enter() {
		return 0, io.ErrClosedPipe
	}
	defer s.ops.Done()
	return s.input.Write(p)
}
func (s *Session) CloseInput() error                  { return s.input.Close() }
func (s *Session) Wait() (process.Termination, error) { <-s.done; return s.proof, s.workErr }
func (s *Session) Status() SessionStatus {
	s.mu.Lock()
	status := SessionStatus{Directory: s.capture.Directory, Nonce: s.capture.Nonce, CallerEOF: s.eof, LocalIOJoined: s.opsJoined, Closed: s.closed}
	s.mu.Unlock()
	select {
	case <-s.done:
		status.Process = s.proof
		status.WorkError = fmt.Sprint(s.workErr)
	default:
		status.Process.State = "running"
	}
	return status
}
func (s *Session) Close() error {
	s.once.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		s.cancel()
		_ = s.input.Close()
		_ = s.output.Close()
		originalClose := s.run.Close()
		<-s.done
		joined := make(chan struct{})
		go func() { s.ops.Wait(); close(joined) }()
		select {
		case <-joined:
			s.mu.Lock()
			s.opsJoined = true
			s.mu.Unlock()
		case <-time.After(5 * time.Second):
			s.closeErr = errors.New("duplex caller reader/writer operations did not join")
		}
		outHash, outErr := captureFileHash(filepath.Join(s.capture.Directory, "stdout"))
		errHash, errErr := captureFileHash(filepath.Join(s.capture.Directory, "stderr"))
		s.closeErr = errors.Join(s.closeErr, s.workErr, originalClose, outErr, errErr)
		record := map[string]any{"kind": "aios.execution-duplex-capture.v1", "status": s.Status(), "stdoutSHA256": outHash, "stderrSHA256": errHash, "closeError": fmt.Sprint(s.closeErr)}
		raw, e := json.Marshal(record)
		if e == nil {
			e = writeCaptureProof(filepath.Join(s.capture.Directory, "capture.json"), raw)
		}
		if e != nil {
			s.capture.Collection = "collection-error"
			s.closeErr = errors.Join(s.closeErr, e)
		}
	})
	return s.closeErr
}

// Cleanup is explicit so consumers can archive original raw streams/status first.
// A failed work result stays failed even when its original resources were joined.
func (s *Session) Cleanup() error {
	e := s.Close()
	s.mu.Lock()
	joined := s.opsJoined
	s.mu.Unlock()
	if !joined {
		return errors.Join(e, errors.New("duplex cleanup requires joined caller IO"))
	}
	return errors.Join(e, s.capture.Close())
}
func captureFileHash(name string) (string, error) {
	f, e := os.Open(name)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func writeCaptureProof(name string, raw []byte) error {
	f, e := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(raw)
	e = errors.Join(e, f.Sync(), f.Close())
	if e != nil {
		return e
	}
	again, e := os.ReadFile(name)
	if e != nil {
		return e
	}
	if digest(again) != digest(raw) {
		return errors.New("duplex proof write readback mismatch")
	}
	return nil
}
