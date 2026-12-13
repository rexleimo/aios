// Package workflow projects the native host through the existing public plan CLI.
package workflow

import (
	"context"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/workflow/transport"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	host "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	WorkspaceRoot, InstallationRoot string
	Input                           io.Reader
	Output, Error                   io.Writer
	// HostFactory is a constructor extension for SDK callers. It is never read
	// from JSON, CLI flags or environment; nil uses the production default.
	HostFactory func(string, string) (*host.Host, error)
}

var parse = transport.Parse
var declarations = transport.Declarations

type statusError struct{ code int }

func (e *statusError) Error() string { return "" }
func (e *statusError) ExitCode() int { return e.code }
func Run(ctx context.Context, args []string, config Config) error {
	sub, options, help, err := parse(args)
	if err != nil {
		return fail(config.Error, err)
	}
	if help {
		_, err = fmt.Fprint(config.Output, `Usage: aios plan [start|status|show|review|set-status|task|add-evidence|capability-evidence|gate|check-done|inject|auto-gate|always-on|hook-user-prompt|statusline] [options]

  --workspace <path>  Select the workspace
  --json              Print JSON output

Examples:
  aios plan show --html
`)
		return err
	}
	return runParsed(ctx, sub, options, config)
}

// RunParsedPlan is the fixed outer CLI transport for the existing parsed plan
// options. It cannot name executables, Rex operations or arbitrary Go methods.
func RunParsedPlan(ctx context.Context, config Config) error {
	raw, err := io.ReadAll(config.Input)
	if err != nil {
		return err
	}
	value, err := p.Parse(raw)
	if err != nil {
		return err
	}
	options := value.Get("options")
	sub := p.S(p.Or(options.Get("subcommand"), "status"))
	config.Input = strings.NewReader(p.S(value.Get("stdinText")))
	return runParsed(ctx, sub, options, config)
}
func runParsed(ctx context.Context, sub string, options p.Value, config Config) error {
	var err error
	if p.Has(options, "reviewDeclaration") && !p.Includes("auto-gate|always-on", sub) {
		return fail(config.Error, fmt.Errorf("review options require plan auto-gate or always-on; hooks accept reviewDeclaration in the payload"))
	}
	root := config.WorkspaceRoot
	if value := p.Trim(options.Get("workspaceRoot")); value != "" {
		root = value
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return fail(config.Error, err)
	}
	installation := rex.ResolveRoot(config.InstallationRoot, root)
	if sub == "hook-user-prompt" {
		return hook(ctx, root, installation, options, config)
	}
	if sub == "task" && !options.Get("proposeContext").Truthy() && !options.Get("confirmContextCandidates").Truthy() {
		options, err = declarations(options)
		if err != nil {
			return fail(config.Error, err)
		}
	}
	if sub == "capability-evidence" {
		options, err = artifacts(root, options)
		if err != nil {
			return fail(config.Error, err)
		}
	}
	if !options.Get("policyMode").Truthy() {
		options.Set("policyMode", p.From(os.Getenv("AIOS_WORKFLOW_POLICY_MODE")))
	}
	h, err := host.Default(root, installation)
	if err != nil {
		return fail(config.Error, err)
	}
	raw, err := h.Plan(ctx, host.PlanOperation{Kind: host.PlanOperationKind(sub), Parameters: p.Bytes(options, 0)})
	if err != nil {
		return fail(config.Error, err)
	}
	value, err := p.Parse(raw)
	if err != nil {
		return fail(config.Error, err)
	}
	if p.Includes("auto-gate|always-on", sub) {
		value.Set("json", p.Bool(options.Get("json").Truthy() || p.S(options.Get("format")) == "json"))
	}
	return display(sub, options, value, config.Output)
}
func fail(output io.Writer, err error) error {
	if output != nil {
		if _, e := fmt.Fprintf(output, "[err] %s\n", err); e != nil {
			return e
		}
	}
	return &statusError{1}
}
func artifacts(root string, options p.Value) (p.Value, error) {
	for _, entry := range []struct{ flag, field string }{{"testability", "testabilityDecision"}, {"requirements", "requirementsDecision"}, {"wayfinder", "wayfinderArtifact"}, {"planning", "planningArtifact"}} {
		source := p.Trim(options.Get(entry.flag + "File"))
		if source == "" {
			continue
		}
		target := filepath.Join(root, source)
		if filepath.IsAbs(source) {
			target = source
		}
		requestedTarget := target
		relative, err := filepath.Rel(root, target)
		if err != nil || relative == ".." || len(relative) > 3 && relative[:3] == ".."+string(filepath.Separator) {
			return options, fmt.Errorf("invalid --%s-file: testability file must resolve inside the selected workspace", entry.flag)
		}
		realRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			return options, err
		}
		realTarget, err := filepath.EvalSymlinks(target)
		if err == nil {
			relative, err = filepath.Rel(realRoot, realTarget)
			if err != nil || relative == ".." || len(relative) > 3 && relative[:3] == ".."+string(filepath.Separator) {
				return options, fmt.Errorf("invalid --%s-file: testability file must resolve inside the selected workspace", entry.flag)
			}
			target = realTarget
		}
		raw, err := os.ReadFile(target)
		if err != nil {
			return options, fmt.Errorf("invalid --%s-file: %s: %w", entry.flag, target, err)
		}
		verified, err := filepath.EvalSymlinks(requestedTarget)
		if err != nil || verified != target {
			return options, fmt.Errorf("invalid --%s-file: testability file must resolve inside the selected workspace", entry.flag)
		}
		value, err := p.Parse(raw)
		if err != nil {
			return options, fmt.Errorf("invalid --%s-file: %s: %w", entry.flag, target, err)
		}
		options.Set(entry.field, value)
	}
	return options, nil
}
func write(output io.Writer, text string) error {
	_, err := io.WriteString(output, text)
	return err
}
