// Package extras wires additional Go-backed CLI commands into the top-level aios CLI.
package extras

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	debugcli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/debug"
	surfaceentry "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	contextcli "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/cli"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/gateway"
)

// Config holds caller-supplied I/O and workspace context for extra CLI routes.
type Config struct {
	Workspace string
	Input     io.Reader
	Output    io.Writer
	Error     io.Writer
}

// Run dispatches additional Go-backed CLI commands. It returns handled=false when
// name is not owned by this package.
func Run(ctx context.Context, name string, args []string, cfg Config) (bool, error) {
	switch name {
	case "contextdb":
		return true, runContextDB(ctx, args, cfg)
	case "cred":
		return true, runCred(ctx, args, cfg)
	case "gateway":
		return true, gateway.RunCLI(ctx, args, cfg.Output, cfg.Error)
	case "debug-hub":
		return true, debugcli.Run(ctx, args, asReadCloser(cfg.Input), cfg.Output, cfg.Error)
	case "clients":
		return true, runClients(ctx, args, cfg)
	case "entropy-gc":
		return true, runEntropyGC(ctx, args, cfg)
	case "judgment":
		return true, runJudgment(ctx, args, cfg)
	case "hud":
		return true, runHUD(ctx, args, cfg)
	case "skill":
		return true, runSkill(ctx, args, cfg)
	default:
		return false, nil
	}
}

func runContextDB(ctx context.Context, args []string, cfg Config) error {
	if len(args) == 0 {
		args = []string{"--help"}
	}
	forwarded := args
	if cfg.Workspace != "" && !isHelpRequest(args) && !hasWorkspaceFlag(args) {
		forwarded = append(append([]string{}, args...), "--workspace", cfg.Workspace)
	}
	return contextcli.Run(ctx, forwarded, cfg.Output)
}

func runCred(ctx context.Context, args []string, cfg Config) error {
	if len(args) == 0 || isHelpRequest(args) {
		_, err := fmt.Fprintln(cfg.Output, "Usage: aios cred <set|get|list|delete|set-username> [args...]")
		return err
	}
	return auth.RunCLI(ctx, args, auth.DefaultConfig(), cfg.Output, cfg.Error)
}

func runClients(ctx context.Context, args []string, cfg Config) error {
	if len(args) == 0 || isHelpRequest(args) {
		_, err := fmt.Fprintln(cfg.Output, "Usage: aios clients <inventory|preview-update <client>|update <client> --confirm --expected-revision <revision>>")
		return err
	}
	return surfaceentry.RunClientManagement(ctx, args, cfg.Output, surfaceentry.DefaultClientManagement())
}

func asReadCloser(r io.Reader) io.ReadCloser {
	if r == nil {
		return io.NopCloser(strings.NewReader(""))
	}
	if rc, ok := r.(io.ReadCloser); ok {
		return rc
	}
	return io.NopCloser(r)
}

func isHelpRequest(args []string) bool {
	return len(args) > 0 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help")
}

func hasWorkspaceFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--workspace" || strings.HasPrefix(arg, "--workspace=") {
			return true
		}
	}
	return false
}

func envMapWithWorkspace(workspace string) map[string]string {
	env := map[string]string{}
	for _, entry := range os.Environ() {
		if k, v, ok := strings.Cut(entry, "="); ok {
			env[k] = v
		}
	}
	if workspace != "" {
		env["AIOS_PROJECT_ROOT"] = workspace
	}
	return env
}
