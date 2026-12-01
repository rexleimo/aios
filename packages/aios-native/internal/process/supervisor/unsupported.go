//go:build !linux && !windows && !darwin

package supervisor

import (
	"errors"
	"os"
	"os/exec"
)

const Supported = false

func Pipe(uintptr) (*os.File, error) { return nil, Enable() }

type Observation struct{}

func Enable() error                                          { return errors.New("kernel descendant joining unavailable") }
func Open(int) (*Observation, error)                         { return nil, Enable() }
func (*Observation) Close() error                            { return nil }
func (*Observation) Wait() error                             { return Enable() }
func Join(*exec.Cmd, <-chan struct{}, func()) (error, error) { return nil, Enable() }
