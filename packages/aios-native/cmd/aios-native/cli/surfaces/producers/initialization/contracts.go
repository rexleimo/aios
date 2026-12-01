// Package initialization owns installation initialization orchestration and its
// project instruction markers. Memo/ContextDB remain the persistence owners.
package initialization

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/compression"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/hooks"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

type MemoryPort interface {
	InitializeWorkspace(context.Context) (bool, error)
	RebuildSkillIndex(context.Context) (int, error)
	EnsureWorkspaceMemory(context.Context) error
}
type IdentityPort interface {
	Ensure(context.Context, string) error
}
type Detector interface {
	Installed(context.Context, string) bool
}
type Step interface {
	Apply(context.Context, Request) error
}
type SkillInstaller interface {
	Install(context.Context, l.Options) error
}

// Request keeps init-only choices explicit: Normalize(lifecycle.Options) maps
// an absent Client to "all", which cannot distinguish detection from --all.
type Request struct {
	Options                                                    l.Options
	Agent                                                      string
	All, YesCompressionTools, YesHeadroomMCP, PiCompatSelfHeal bool
	Agents                                                     []string
	InstallRoot, Workspace                                     string
}
type Config struct {
	InstallRoot, Workspace, Home                               string
	Environment                                                map[string]string
	Homes                                                      map[string]string
	Agent                                                      string
	All, YesCompressionTools, YesHeadroomMCP, PiCompatSelfHeal bool
	Clock                                                      func() time.Time
	Workflow                                                   l.WorkflowPort
	Memory                                                     MemoryPort
	Identity                                                   IdentityPort
	Detector                                                   Detector
	Hooks                                                      *hooks.Service
	ToolConsent                                                compression.Consent
	HeadroomMCP                                                compression.HeadroomMCP
	Compression, Migration, Pi, Zcode, Rex                     Step
	Skills                                                     SkillInstaller
	Output, Warning                                            io.Writer
}
type Warning struct{ Step, Detail string }
type Report struct {
	Agents           []string
	WorkspaceCreated bool
	SkillsIndexed    int
	Markers          []MarkerResult
	Hooks            []hooks.Result
	Warnings         []Warning
	Missing          []string
	Complete         bool
}

// MissingOwner is explicit incomplete composition, never a successful no-op.
type MissingOwner struct{ Operation string }

func (e *MissingOwner) Error() string {
	return fmt.Sprintf("canonical init owner unavailable: %s", e.Operation)
}

type Incomplete struct{ Missing []string }

func (e *Incomplete) Error() string {
	return fmt.Sprintf("init incomplete: canonical operations unavailable: %v", e.Missing)
}
