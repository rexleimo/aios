package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func (s *Service) runGit(ctx context.Context, root string, args ...string) (string, error) {
	executable := s.config.GitExecutable
	if executable == "" {
		var err error
		executable, err = exec.LookPath("git")
		if err != nil {
			return "", err
		}
	}
	var out, stderr bytes.Buffer
	child, err := native.StartOwned(ctx, native.Spec{Path: executable, Args: args, Cwd: root, Env: s.config.Environment}, nil, &out, &stderr)
	if err != nil {
		return "", err
	}
	termination, waitErr := child.Wait()
	closeErr := child.Close()
	if err = errors.Join(waitErr, closeErr); err != nil {
		return "", err
	}
	if termination.ChildExit != 0 {
		return "", fmt.Errorf("git %s failed with exit %d: %s", strings.Join(args, " "), termination.ChildExit, strings.TrimSpace(stderr.String()))
	}
	if !termination.ReadersJoined || !termination.InputJoined || !termination.OwnedTreeGone || termination.CleanupError != nil {
		return "", fmt.Errorf("git resource settlement unproven: %+v", termination)
	}
	return out.String(), nil
}
func (s *Service) git(ctx context.Context, root string, o l.Options) error {
	status, err := s.runGit(ctx, root, "status", "--porcelain")
	if err != nil {
		return err
	}
	if strings.TrimSpace(status) != "" {
		if s.config.Output != nil {
			fmt.Fprintln(s.config.Output, "[warn] runtime self-update skipped: git worktree has local changes")
		}
		return s.post(ctx, root, o)
	}
	if _, err = s.runGit(ctx, root, "pull", "--ff-only"); err != nil {
		return err
	}
	if _, err = s.runGit(ctx, root, "submodule", "update", "--init", "--recursive"); err != nil {
		return err
	}
	return s.post(ctx, root, o)
}
