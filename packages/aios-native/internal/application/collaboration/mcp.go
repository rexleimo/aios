package collaboration

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// MCP supplies the inward, stdlib-only consumer contract. Surfaces owns protocol
// registration and request lifetime; the application owns orchestration.
type MCP struct{ config Config }

func NewMCP(config Config) *MCP {
	if config.Caller.Env == nil {
		config.Caller.Env = os.Environ()
	}
	config.Caller.Env = append([]string{}, config.Caller.Env...)
	return &MCP{config: config}
}

//go:embed mcp-definition.json
var mcpDefinition []byte

func (m *MCP) MCPOrchestrateDefinition() []byte { return append([]byte(nil), mcpDefinition...) }

type mcpRequestError struct{ message string }

func (e *mcpRequestError) Error() string             { return e.message }
func (e *mcpRequestError) MCPFailure() (int, string) { return -32602, e.message }

func mcpInput(raw []byte, label string) (j.Value, error) {
	if len(raw) == 0 {
		return j.Obj(), nil
	}
	value, err := j.Parse(raw)
	if err != nil || value.Kind != j.Object {
		return j.Value{}, &mcpRequestError{label + " must be a JSON object"}
	}
	return value, nil
}
func mcpText(values ...j.Value) string {
	values = append(values, j.Str(""))
	return text16.TrimSpace(j.First(values...).JSString())
}
func mcpOptions(params j.Value) application.Options {
	task := mcpText(params.Get("context_task"), params.Get("contextTaskId"))
	title := mcpText(params.Get("task"), params.Get("taskTitle"))
	if title == "" {
		title = "MCP orchestration"
		if task != "" {
			title = "Structured task " + task
		}
	}
	budget := j.First(params.Get("context_budget"), params.Get("contextBudget"), j.Num(12000)).JSNumber()
	if math.IsNaN(budget) || math.IsInf(budget, 0) || budget <= 0 {
		budget = 12000
	}
	maximum := int(^uint(0) >> 1)
	units := maximum
	if budget < float64(maximum) {
		units = int(budget)
	}
	preflight := "none"
	if value := params.Get("preflight"); value.Kind == j.String && value.Text == "auto" {
		preflight = "auto"
	}
	return application.Options{Task: title, ContextTask: task, ContextBudget: units, Session: mcpText(params.Get("sessionId"), params.Get("session_id")), PlanPath: mcpText(params.Get("plan_path"), params.Get("planPath")), Preflight: preflight, Dispatch: "local", Mode: "dry-run", Format: "json"}
}

// Host context accepts workspace, installation, and env (string-valued overrides).
// Arguments can select workspace but cannot override host installation or env.
// Every call owns one canonical factory/store, closed before returning its result.
func (m *MCP) configuration(params, host j.Value) (Config, error) {
	config := m.config
	workspace := j.First(params.Get("workspace"), host.Get("workspace"), j.Str(config.Workspace))
	root := workspace.JSString()
	if !workspace.Truthy() {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return config, err
		}
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return config, err
	}
	config.Workspace = root
	if installation := host.Get("installation"); installation.Truthy() {
		if installation.Kind != j.String {
			return config, &mcpRequestError{"host installation must be a string"}
		}
		config.Installation = installation.Text
	}
	if value := host.Get("env"); value.Kind != j.Undefined {
		if value.Kind != j.Object {
			return config, &mcpRequestError{"host env must be a string-valued object"}
		}
		env := map[string]string{}
		for _, entry := range config.Caller.Env {
			if key, value, ok := strings.Cut(entry, "="); ok {
				env[key] = value
			}
		}
		for _, key := range value.Keys() {
			item := value.Get(key)
			if item.Kind != j.String {
				return config, &mcpRequestError{"host env must be a string-valued object"}
			}
			env[key] = item.Text
		}
		keys := []string{}
		for key := range env {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		config.Caller.Env = []string{}
		for _, key := range keys {
			config.Caller.Env = append(config.Caller.Env, key+"="+env[key])
		}
	}
	config.Caller.CWD = root
	config.Caller.InstallRoot = config.Installation
	config.Output, config.Error = io.Discard, io.Discard
	return config, nil
}
func executeMCP(ctx context.Context, config Config, options application.Options) (report map[string]any, runErr error) {
	owner, err := New(config)
	if err != nil {
		return nil, err
	}
	defer func() { runErr = errors.Join(runErr, owner.Close()) }()
	result, err := owner.Team.Orchestrate(ctx, options)
	return result.Report, err
}
func (m *MCP) MCPOrchestrate(ctx context.Context, arguments, callContext []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	params, err := mcpInput(arguments, "arguments")
	if err != nil {
		return nil, err
	}
	host, err := mcpInput(callContext, "host context")
	if err != nil {
		return nil, err
	}
	config, err := m.configuration(params, host)
	if err != nil {
		return nil, err
	}
	report, err := executeMCP(ctx, config, mcpOptions(params))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	text := ""
	if err != nil {
		text = "aios_orchestrate failed: " + err.Error()
	} else {
		raw, encodeErr := reporting.ReportJSON(report)
		if encodeErr != nil {
			return nil, encodeErr
		}
		text = string(raw)
	}
	return j.Stringify(j.Obj(j.Field("content", j.Arr(j.Obj(j.Field("type", j.Str("text")), j.Field("text", j.Str(text)))))), 0)
}
