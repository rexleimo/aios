package workflow

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	host "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	candidates "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/context"
)

// RunMCP accepts only the six existing planning tools. MCP-specific aliases and
// omitted channels are intentionally independent of CLI flag normalization.
func RunMCP(ctx context.Context, config Config) error {
	raw, err := io.ReadAll(config.Input)
	if err != nil {
		return err
	}
	input, err := p.Parse(raw)
	if err != nil {
		return err
	}
	name := p.S(input.Get("name"))
	params := input.Get("arguments")
	root := p.S(p.Or(params.Get("workspace"), config.WorkspaceRoot))
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	h, err := host.Default(root, config.InstallationRoot)
	if err != nil {
		return err
	}
	result, err := mcpTool(ctx, h, root, name, params)
	text := ""
	if err != nil {
		text = name + " failed: " + err.Error()
	} else if result.Kind == p.StringKind {
		text = result.Text
	} else {
		text = string(p.Bytes(result, 2))
	}
	_, err = config.Output.Write(append(p.Bytes(p.Object("content", p.Arr(p.Object("type", "text", "text", text))), 0), '\n'))
	return err
}
func mcpTool(ctx context.Context, h *host.Host, root, name string, params p.Value) (p.Value, error) {
	kind := ""
	options := p.Obj()
	switch name {
	case "aios_plan_start":
		title := p.First(params.Get("title"), params.Get("objective"))
		if !title.Truthy() {
			return p.Str("aios_plan_start requires title (or objective)"), nil
		}
		kind = "start"
		options = p.Object("title", title, "objective", p.Or(params.Get("objective"), title), "client", p.Or(params.Get("client"), "unknown"), "sessionId", p.First(params.Get("sessionId"), params.Get("session_id"), p.Str("")), "source", "mcp:aios_plan_start")
	case "aios_plan_status":
		inspection, err := h.Inspect(ctx)
		if err != nil {
			return p.Value{}, err
		}
		active, err := p.Parse(inspection.LegacyView.Value)
		if err != nil {
			return p.Value{}, err
		}
		return p.Object("active", active, "injection", p.Injection(active)), nil
	case "aios_plan_gate":
		if !params.Get("status").Truthy() {
			return p.Str("aios_plan_gate requires status"), nil
		}
		kind = "set-status"
		options = p.Object("status", params.Get("status"), "note", p.Or(params.Get("note"), ""))
	case "aios_plan_auto_gate":
		kind = "auto-gate"
		options = p.Object("message", p.First(params.Get("message"), params.Get("prompt"), params.Get("objective"), p.Str("")), "client", p.Or(params.Get("client"), "unknown"), "sessionId", p.First(params.Get("sessionId"), params.Get("session_id"), p.Str("")), "policyMode", p.First(params.Get("policyMode"), params.Get("policy_mode"), p.Str(os.Getenv("AIOS_WORKFLOW_POLICY_MODE"))), "explicitIntent", p.First(params.Get("explicitIntent"), params.Get("intent"), p.Null()), "dryRun", p.First(params.Get("dryRun"), params.Get("dry_run")).Truthy(), "source", "auto-gate")
		if declared := params.Get("reviewDeclaration"); declared.Kind != p.Missing {
			options.Set("reviewDeclaration", declared)
		}
	case "aios_plan_task":
		id := p.Trim(p.First(params.Get("task_id"), params.Get("taskId")))
		if id == "" {
			return p.Str("aios_plan_task requires task_id"), nil
		}
		action := p.Trim(p.Or(params.Get("action"), "propose_context"))
		if action != "status" && action != "propose_context" {
			return p.Str("aios_plan_task action must be propose_context or status"), nil
		}
		store, err := storage.New(root)
		if err != nil {
			return p.Value{}, err
		}
		candidate := candidates.Candidates{Store: store}
		if action == "status" {
			proposal, err := candidate.Read(id)
			return p.Object("proposal", proposal), err
		}
		var proposal p.Value
		err = storage.WithPlanning(ctx, store, func(ctx context.Context, session storage.PublicationIO) error {
			var e error
			maximum := 12
			if params.Get("max_candidates").Kind != p.Missing {
				number := params.Get("max_candidates").Number()
				if !math.IsNaN(number) && !math.IsInf(number, 0) {
					maximum = int(max(1, math.Min(50, math.Floor(number))))
				}
			}
			proposal, e = (candidates.Candidates{Store: session}).ProposeLimited(ctx, id, params.Get("targets"), "mcp:aios_plan_task", maximum)
			return e
		})
		return p.Object("proposal", proposal, "confirmationRequired", true, "confirmationCommand", p.Object("executable", "aios", "args", p.Arr(p.Str("plan"), p.Str("task"), p.Str(id), p.Str("--confirm-context-candidates")))), err
	case "aios_capability_evidence":
		kind = "capability-evidence"
		options = p.Object("activationId", p.First(params.Get("activationId"), params.Get("activation_id")), "commandToken", p.First(params.Get("commandToken"), params.Get("command_token")), "evidence", params.Get("evidence"))
		for _, entry := range []struct{ key, alias string }{{"testabilityDecision", "testability_decision"}, {"requirementsDecision", "requirements_decision"}, {"wayfinderArtifact", "wayfinder_artifact"}, {"planningArtifact", "planning_artifact"}} {
			value := p.First(params.Get(entry.key), params.Get(entry.alias))
			if entry.key == "planningArtifact" {
				value = p.First(value, params.Get("deliveryTicket"), params.Get("delivery_ticket"))
			}
			if value.Kind != p.Missing {
				options.Set(entry.key, value)
			}
		}
	default:
		return p.Value{}, fmt.Errorf("unknown native planning MCP tool: %s", name)
	}
	raw, err := h.Plan(ctx, host.PlanOperation{Kind: host.PlanOperationKind(kind), Parameters: p.Bytes(options, 0)})
	if err != nil {
		return p.Value{}, err
	}
	return p.Parse(raw)
}
