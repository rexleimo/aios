// Package diagnostics binds closed quality operations to retained process
// owners and actual native diagnostic gates. Action strings never reach exec.
package diagnostics

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/doctor"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/preflight"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type BoundFile struct{ Path, SHA256 string }
type Tool struct {
	Executable   BoundFile
	Prefix       []string
	Dependencies []BoundFile
}
type Architecture interface {
	Inspect(context.Context, string) (string, string, error)
}
type QualityChecks struct {
	NPM, Git, Ripgrep Tool
	Environment       []string
	Diagnostics       doctor.Gates
	Architecture      Architecture
	Observe           func(string, process.Termination)
}

func Bind(file string) (BoundFile, error) {
	if !filepath.IsAbs(file) {
		return BoundFile{}, fmt.Errorf("quality tool must have an absolute path")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return BoundFile{}, err
	}
	sum := sha256.Sum256(data)
	return BoundFile{file, hex.EncodeToString(sum[:])}, nil
}
func verify(tool Tool) error {
	for _, binding := range append([]BoundFile{tool.Executable}, tool.Dependencies...) {
		actual, err := Bind(binding.Path)
		if err != nil {
			return err
		}
		if binding.SHA256 == "" || actual.SHA256 != binding.SHA256 {
			return fmt.Errorf("quality tool source identity changed: %s", binding.Path)
		}
	}
	return nil
}
func (q QualityChecks) Check(ctx context.Context, id, root string, o preflight.QualityOptions) (preflight.CheckObservation, error) {
	if err := ctx.Err(); err != nil {
		return preflight.CheckObservation{}, err
	}
	if id == "architecture" {
		if q.Architecture == nil {
			return preflight.CheckObservation{}, fmt.Errorf("canonical architecture governance producer unavailable")
		}
		status, detail, err := q.Architecture.Inspect(ctx, root)
		code := 1
		if status == "OK" {
			code = 0
		}
		return preflight.CheckObservation{ExitCode: code, Status: status, Stdout: detail}, err
	}
	if id == "security" {
		if q.Diagnostics == nil {
			return preflight.CheckObservation{}, fmt.Errorf("canonical security diagnostic producer unavailable")
		}
		check, warnings, err := q.Diagnostics.Inspect(ctx, "doctor:security", doctor.Options{GlobalSecurity: o.GlobalSecurity})
		code := 0
		if check.Status == "error" || warnings > 0 {
			code = 1
		}
		return preflight.CheckObservation{ExitCode: code, Stdout: check.Note}, err
	}
	tool, args, cwd := q.NPM, []string{}, filepath.Join(root, "mcp-server")
	switch id {
	case "build":
		args = []string{"run", "build"}
	case "types":
		args = []string{"run", "typecheck"}
	case "scripts":
		args = []string{"run", "test:scripts"}
		cwd = root
	case "contextdb":
		args = []string{"run", "test:contextdb"}
	case "git":
		tool, args, cwd = q.Git, []string{"status", "--short"}, root
	case "logs":
		tool, cwd = q.Ripgrep, root
		args = []string{"-n"}
		for _, glob := range logExclusions {
			args = append(args, "-g", glob)
		}
		args = append(args, `console\.log`, "scripts", "mcp-server/src")
	default:
		return preflight.CheckObservation{}, fmt.Errorf("unsupported native quality check: %s", id)
	}
	if q.Environment == nil {
		return preflight.CheckObservation{}, fmt.Errorf("quality tool environment must be explicitly captured")
	}
	if err := verify(tool); err != nil {
		return preflight.CheckObservation{}, err
	}
	var stdout, stderr bytes.Buffer
	args = append(append([]string{}, tool.Prefix...), args...)
	run, err := process.StartOwned(ctx, process.Spec{Path: tool.Executable.Path, Args: args, Cwd: cwd, Env: append([]string{}, q.Environment...)}, io.NopCloser(strings.NewReader("")), &stdout, &stderr)
	if err != nil {
		var settled interface {
			error
			StartupSettlement() (bool, process.Termination)
		}
		if errors.As(err, &settled) && q.Observe != nil {
			_, proof := settled.StartupSettlement()
			q.Observe(id, proof)
		}
		return preflight.CheckObservation{}, err
	}
	termination, waitErr := run.Wait()
	if q.Observe != nil {
		q.Observe(id, termination)
	}
	actual := preflight.CheckObservation{ExitCode: termination.ChildExit, Stdout: stdout.String(), Stderr: stderr.String()}
	if err := verify(tool); err != nil {
		return actual, err
	}
	if ctx.Err() != nil {
		return actual, ctx.Err()
	}
	if !termination.ReadersJoined || !termination.InputJoined || !termination.OwnedTreeGone || termination.CleanupError != nil {
		return actual, fmt.Errorf("quality command lifetime unproven: %v", waitErr)
	}
	// An ordinary nonzero command exit is a measured failed check, not a failed
	// transport. Preserve stdout/stderr and continue to the remaining gates.
	if waitErr != nil && termination.ChildExit < 0 {
		return actual, waitErr
	}
	return actual, nil
}

var logExclusions = []string{
	"!scripts/tests/**", "!scripts/contextdb-shell-bridge.mjs", "!scripts/ctx-agent-core.mjs", "!scripts/doctor-bootstrap-task.mjs", "!scripts/lib/execution/lifecycle/quality-gate.mjs", "!mcp-server/src/contextdb/shell/cli.ts", "!scripts/rl-shell-v1.mjs", "!scripts/rl-mixed-v1.mjs", "!scripts/generate-rl-shell-v1-benchmark.mjs", "!scripts/generate-orchestrator-agents.mjs", "!scripts/sync-skills.mjs", "!scripts/sync-native.mjs", "!scripts/check-native-sync.mjs", "!scripts/check-site-sync.mjs", "!scripts/materialize-release-local-outputs.mjs", "!scripts/perf-orchestrate-learn-eval-smoke.mjs", "!scripts/perf-team-status-watch-smoke.mjs", "!scripts/lib/execution/tui-ink/app/cli.tsx", "!scripts/lib/execution/tui-ink/app/index.tsx",
}
