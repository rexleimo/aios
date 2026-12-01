package execution

import (
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"strings"
)

// ResolveWorkspace uses the original caller for Git and retains actual capture
// ownership. Failed Git lookup falls back; an unproven lifetime remains an error.
func ResolveWorkspace(ctx context.Context, caller turn.LaunchContext) (string, error) {
	result, e := (clients.NativeProcess{}).Capture(ctx, clients.Invocation{Command: "git", Args: []string{"-C", caller.CWD, "rev-parse", "--show-toplevel"}, Caller: caller})
	if result.Capture != nil {
		e = errors.Join(e, result.Capture.Close())
	}
	if e != nil {
		return "", e
	}
	if result.ExitCode == 0 {
		return strings.TrimSpace(result.ProtocolOutput), nil
	}
	return caller.CWD, nil
}
