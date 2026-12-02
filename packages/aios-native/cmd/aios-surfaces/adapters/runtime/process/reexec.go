package process

import (
	"context"
	"fmt"
	"io"

	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type Reexec struct {
	Artifacts     d.Artifact
	Output, Error io.Writer
	Settlement    native.Termination
}

func (r *Reexec) Run(ctx context.Context, runtime d.Runtime, args []string, cwd string, env []string) error {
	if r.Artifacts == nil {
		return fmt.Errorf("native runtime authenticator unavailable")
	}
	current, err := r.Artifacts.Authenticate(ctx, runtime.Root)
	if err != nil {
		return err
	}
	if current.Executable != runtime.Executable || current.SHA256 != runtime.SHA256 {
		return fmt.Errorf("native runtime identity changed before reexec")
	}
	owned, err := native.StartOwned(ctx, native.Spec{Path: current.Executable, Args: args, Cwd: cwd, Env: env}, nil, r.Output, r.Error)
	if err != nil {
		return err
	}
	defer owned.Close()
	termination, err := owned.Wait()
	r.Settlement = termination
	if err != nil {
		return fmt.Errorf("fresh native update: %w", err)
	}
	if termination.ChildExit != 0 || !termination.ReadersJoined || !termination.InputJoined || !termination.OwnedTreeGone || termination.CleanupError != nil {
		return fmt.Errorf("fresh native update resource settlement unproven: state=%s exit=%d cleanup=%v", termination.State, termination.ChildExit, termination.CleanupError)
	}
	return nil
}
