package workflow

import (
	"context"
	"fmt"
	host "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/surface"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func installationRoot(config Config) string {
	if config.InstallationRoot != "" {
		return config.InstallationRoot
	}
	if root := os.Getenv("AIOS_ROOT_DIR"); root != "" {
		return root
	}
	return config.WorkspaceRoot
}
func RunWorkflow(ctx context.Context, args []string, config Config) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	id := ""
	if len(args) > 1 && args[0] == "run" && !strings.HasPrefix(args[1], "-") {
		id = args[1]
		args = append([]string{args[0]}, args[2:]...)
	}
	sub, options, help, err := parse(args)
	if err != nil {
		return fail(config.Error, err)
	}
	if help {
		_, err = fmt.Fprintln(config.Output, "Usage: aios workflow list | run <workflow-id> --dry-run [--json]")
		return err
	}
	options.Set("subcommand", j.Str(sub))
	if id != "" {
		options.Set("workflowId", j.Str(id))
	}
	return renderWorkflow(ctx, options, config)
}
func RunParsedWorkflow(ctx context.Context, config Config) error {
	raw, err := io.ReadAll(config.Input)
	if err != nil {
		return err
	}
	v, err := j.Parse(raw)
	if err != nil {
		return err
	}
	return renderWorkflow(ctx, v.Get("options"), config)
}
func workflowCommand(ctx context.Context, options j.Value, config Config, override j.Value) (j.Value, error) {
	root := config.WorkspaceRoot
	if options.Get("workspaceRoot").Truthy() {
		root = p.S(options.Get("workspaceRoot"))
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return j.Value{}, err
	}
	dry := options.Get("dryRun").Truthy() || p.S(options.Get("executionMode")) == "dry-run"
	prepared := override
	if prepared.Kind == j.Undefined {
		prepared, err = surface.Prepare(ctx, surface.Preparation{Root: root, Fix: !dry, Surface: surface.Config{DryRun: dry}})
		if err != nil {
			return j.Value{}, err
		}
	}
	if prepared.Get("runtime").Truthy() && !prepared.Get("rex").Get("ready").Truthy() {
		return j.Value{}, fmt.Errorf("rex-harness is required for AIOS intelligent planning: %s", p.S(prepared.Get("rex").Get("fixHint")))
	}
	sub := strings.ToLower(p.Trim(p.Or(options.Get("subcommand"), "list")))
	h, err := host.Default(root, installationRoot(config))
	if err != nil {
		return j.Value{}, err
	}
	request := host.RecipeRequest{SourceRoot: root, EvidenceRoot: root}
	var raw []byte
	switch sub {
	case "list":
		raw, err = h.ListWorkflowRecipes(ctx, request)
	case "run":
		if !dry {
			return j.Value{}, fmt.Errorf("workflow run currently requires --dry-run until managed live execution evidence gates are implemented")
		}
		request.WorkflowID = host.Text(p.S(p.Default(options.Get("workflowId"), "adaptive-software-delivery")))
		request.Task = host.Text(p.S(p.Default(options.Get("task"), "")))
		raw, err = h.PreviewWorkflow(ctx, request)
	default:
		return j.Value{}, fmt.Errorf("workflow requires subcommand: list or run")
	}
	if err != nil {
		return j.Value{}, err
	}
	value, err := j.Parse(raw)
	if err != nil {
		return j.Value{}, err
	}
	value.Set("workflowSurface", prepared)
	code := 0
	if sub == "list" {
		for _, recipe := range p.List(value.Get("recipes")) {
			if !recipe.Get("liveReady").Truthy() {
				code = 1
			}
		}
	} else if p.S(value.Get("status")) == "blocked" {
		code = 1
	}
	return p.Object("exitCode", code, "report", value), nil
}
func renderWorkflow(ctx context.Context, options j.Value, config Config) error {
	result, err := workflowCommand(ctx, options, config, j.Value{})
	if err != nil {
		return fail(config.Error, err)
	}
	value := result.Get("report")
	sub := strings.ToLower(p.Trim(p.Or(options.Get("subcommand"), "list")))
	text := ""
	if options.Get("json").Truthy() || p.S(options.Get("format")) == "json" {
		text = string(p.Bytes(value, 2)) + "\n"
	} else if sub == "run" {
		text = p.S(value.Get("workflowId")) + ": " + p.S(value.Get("status")) + "\n"
	} else {
		lines := []string{"AIOS workflow recipes (" + p.S(value.Get("policy")) + ")"}
		for _, recipe := range p.List(value.Get("recipes")) {
			status := "blocked"
			if recipe.Get("liveReady").Truthy() {
				status = "ready"
			}
			lines = append(lines, "- "+p.S(recipe.Get("workflowId"))+": "+status)
			stages := []string{}
			for _, stage := range p.List(recipe.Get("stages")) {
				stages = append(stages, p.S(stage.Get("id"))+":"+p.S(p.Or(stage.Get("agentId"), stage.Get("agentRole"))))
			}
			lines = append(lines, "  stages: "+strings.Join(stages, " -> "))
			blockers := []string{}
			for _, item := range p.List(recipe.Get("blockers")) {
				blockers = append(blockers, p.S(item))
			}
			if len(blockers) > 0 {
				lines = append(lines, "  blockers: "+strings.Join(blockers, "; "))
			}
		}
		text = strings.Join(lines, "\n") + "\n"
	}
	if err = write(config.Output, text); err != nil {
		return err
	}
	if result.Get("exitCode").Num != 0 {
		return &statusError{int(result.Get("exitCode").Num)}
	}
	return nil
}
