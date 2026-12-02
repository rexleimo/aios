package update

import (
	"context"
	"fmt"
	"strings"

	process "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/process"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

// RuntimeRunner establishes the authenticated new installation as authority.
// Distribution.Reexec already stripped the inherited root variables; seeding the
// selected authenticated root is essential because cli.Run otherwise uses cwd.
type RuntimeRunner struct {
	Owner       *process.Reexec
	ProjectRoot string
}

func (r *RuntimeRunner) Run(ctx context.Context, selected d.Runtime, args []string, cwd string, env []string) error {
	if r.Owner == nil {
		return fmt.Errorf("native reexec process owner unavailable")
	}
	next := []string{}
	for _, pair := range env {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "AIOS_ROOT", "AIOS_ROOT_DIR", "AIOS_INSTALL_DIR", "AIOS_PROJECT_ROOT":
			continue
		}
		next = append(next, pair)
	}
	next = append(next, "AIOS_ROOT_DIR="+selected.Root)
	if r.ProjectRoot != "" {
		next = append(next, "AIOS_PROJECT_ROOT="+r.ProjectRoot)
	}
	return r.Owner.Run(ctx, selected, args, cwd, next)
}
