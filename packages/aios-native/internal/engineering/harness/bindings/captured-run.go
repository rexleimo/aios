package bindings

import (
	"bytes"
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	team "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"sync"
)

// capturedRun consumes the exact printed streams of a native managed Run, as the
// old nested ctx-agent process did. Canonical Provider protocol and TurnResult
// remain untouched; no shell, second client strategy or inner hook is introduced.
type capturedRun struct {
	config         Config
	mu             sync.Mutex
	stdout, stderr bytes.Buffer
}

func (r *capturedRun) Run(ctx context.Context, in execution.TurnInput) (result execution.TurnResult, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stdout.Reset()
	r.stderr.Reset()
	workspace := in.Options.Workspace
	if workspace == "" {
		workspace = r.config.Workspace
	}
	executor, owner, _, err := team.NewExecution(workspace, r.config.Installation, in.Caller, &r.stdout, &r.stderr)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, owner.Close()) }()
	return executor.Run(ctx, in)
}
func (r *capturedRun) Transcript() (string, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stdout.String(), r.stderr.String()
}
