// Package compression owns Init's community-tool detection, consent and
// installation sequence. Native process ownership remains internal/process.
package compression

import (
	"context"
	"io"
	"time"
)

type Capture struct {
	Status         int
	Stdout, Stderr string
	Started        bool
	TimedOut       bool
}
type Executor interface {
	Capture(context.Context, string, []string, time.Duration) (Capture, error)
	Script(context.Context, string, time.Duration) (bool, error)
}
type Consent interface {
	Confirm(context.Context, string) (string, error)
}
type Registration struct {
	Agents       []string
	HeadroomPath string
	Consent      bool
	Mode         string
	DryRun       bool
}
type HeadroomMCP interface {
	Register(context.Context, Registration) (map[string]string, error)
}
type Config struct {
	Home, Workspace, Platform, Arch string
	Environment                     map[string]string
	Executor                        Executor
	Consent                         Consent
	HeadroomMCP                     HeadroomMCP
	Output                          io.Writer
}
type Options struct {
	DryRun, YesCompressionTools, YesHeadroomMCP bool
	Agents                                      []string
}
type Result struct {
	RTK         string            `json:"rtk"`
	Caveman     string            `json:"caveman"`
	Headroom    string            `json:"headroom"`
	HeadroomMCP map[string]string `json:"headroomMcp"`
}
type MissingOwner struct{ Operation string }

func (e *MissingOwner) Error() string {
	return "canonical compression owner unavailable: " + e.Operation
}

// ProbeTimeout marks a per-probe deadline as inconclusive rather than missing.
type ProbeTimeout struct{ Command string }

func (e *ProbeTimeout) Error() string {
	return "compression tool probe timed out (inconclusive): " + e.Command
}

func (e *ProbeTimeout) Unwrap() error { return context.DeadlineExceeded }
