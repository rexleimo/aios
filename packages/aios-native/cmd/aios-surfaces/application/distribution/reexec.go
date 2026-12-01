package distribution

import (
	"context"
	"fmt"
	"strings"
)

func Reexec(ctx context.Context, artifacts Artifact, runner Runner, root, cwd string, args, environment []string) error {
	if artifacts == nil || runner == nil {
		return fmt.Errorf("authenticated reexec owners unavailable")
	}
	if !disjoint(root, cwd) {
		return fmt.Errorf("fresh runtime cwd must be outside installation")
	}
	runtime, err := artifacts.Authenticate(ctx, root)
	if err != nil {
		return err
	}
	env := []string{}
	for _, entry := range environment {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "AIOS_ROOT", "AIOS_ROOT_DIR", "AIOS_INSTALL_DIR":
			continue
		}
		env = append(env, entry)
	}
	argv := append([]string{"cli", "update", "--skip-self-update"}, args...)
	return runner.Run(ctx, runtime, argv, cwd, env)
}
