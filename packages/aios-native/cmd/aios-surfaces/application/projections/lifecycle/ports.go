package lifecycle

import (
	"context"
	"io"
)

// ReadState is the only dependency required by a setup preview. Constructing a
// plan cannot invoke component writers, readiness repair or bootstrap.
type StateReader interface {
	ReadState(context.Context, string) ([]string, error)
}
type StateWriter interface {
	WriteState(context.Context, string, []string) error
}
type ComponentPort interface {
	Install(context.Context, string, Options) error
	Doctor(context.Context, string, Options) error
	Uninstall(context.Context, string, Options) error
}
type WorkflowPort interface {
	Prepare(context.Context, bool) error
}
type InitPort interface {
	Initialize(context.Context, Options) error
}
type Service struct {
	ProjectRoot string
	Reader      StateReader
	Writer      StateWriter
	Components  ComponentPort
	Workflow    WorkflowPort
	Init        InitPort
	Output      io.Writer
}
