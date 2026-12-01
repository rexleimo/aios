package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os/exec"
)

type GitPort interface {
	Run(context.Context, string, ...string) (string, error)
}
type NativeGit struct{ Env []string }

func (g NativeGit) Run(ctx context.Context, root string, args ...string) (string, error) {
	executable, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	var stdout, stderr bytes.Buffer
	run, err := process.StartOwned(ctx, process.Spec{Path: executable, Args: args, Cwd: root, Env: g.Env}, nil, &stdout, &stderr)
	if err != nil {
		return "", err
	}
	proof, waitErr := run.Wait()
	if proof.CleanupError != nil || !proof.OwnedTreeGone || !proof.ReadersJoined || !proof.InputJoined {
		return "", errors.Join(waitErr, proof.CleanupError, errors.New("git owned resources not joined"))
	}
	if waitErr != nil || proof.ChildExit != 0 {
		return "", fmt.Errorf("git %v: %s", args, text16.TrimSpace(text16.DecodeUTF8(append(stderr.Bytes(), stdout.Bytes()...))))
	}
	return text16.TrimSpace(text16.DecodeUTF8(stdout.Bytes())), nil
}
