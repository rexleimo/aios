package transports

import (
	"context"
	"errors"
	"os/exec"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

// Only legacy disposal projects process-exit errors away. Work errors remain on
// the actual transport and Wait; filesystem, IO and ownership failures propagate.
func piDisposalError(err error, cancelledCleanly bool) error {
	if err == nil || cancelledCleanly && err == context.Canceled {
		return nil
	}
	if _, ok := err.(*exec.ExitError); ok {
		return nil
	}
	if children, ok := err.(interface{ Unwrap() []error }); ok {
		var failures []error
		for _, child := range children.Unwrap() {
			failures = append(failures, piDisposalError(child, cancelledCleanly))
		}
		return errors.Join(failures...)
	}
	return err
}

func (s *PiSession) Wait() (process.Termination, error) {
	s.mu.Lock()
	done, startErr := s.done, s.startErr
	s.mu.Unlock()
	if done == nil {
		return process.Termination{}, errors.New("pi RPC session is not started")
	}
	<-done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.proof, errors.Join(startErr, s.waitErr)
}
func (s *PiSession) CloseInput() error {
	s.mu.Lock()
	run := s.run
	s.mu.Unlock()
	if run == nil {
		return errors.New("pi RPC session is not started")
	}
	return run.CloseInput()
}
func (s *PiSession) TransportStatus() clients.SessionStatus {
	s.mu.Lock()
	run := s.run
	s.mu.Unlock()
	if run == nil {
		return clients.SessionStatus{}
	}
	return run.Status()
}
func (s *PiSession) TransportCloseError() error {
	s.mu.Lock()
	done := s.closeDone
	s.mu.Unlock()
	select {
	case <-done:
		return s.transportCloseErr
	default:
		return nil
	}
}
func (s *PiSession) Cleanup() error {
	closeErr := s.Close()
	s.mu.Lock()
	run := s.run
	s.mu.Unlock()
	if run == nil {
		return closeErr
	}
	return errors.Join(closeErr, run.Cleanup())
}

// Dispose is the business transport's terminal disposal barrier, including its
// owned capture files. Raw work failures remain available through Wait and
// TransportCloseError; ownership, IO and filesystem failures still propagate.
func (s *PiSession) Dispose() error {
	err := s.Cleanup()
	status := s.TransportStatus()
	proof := status.Process
	cancelledCleanly := status.Closed && status.LocalIOJoined && proof.State == "cancelled-clean" &&
		proof.OwnedTreeGone && proof.InputJoined && proof.ReadersJoined && proof.CleanupError == nil
	return piDisposalError(err, cancelledCleanly)
}
func (s *PiSession) Termination() process.Termination {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.proof
}
