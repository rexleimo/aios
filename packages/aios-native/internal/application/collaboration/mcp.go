package collaboration

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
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

func mcpInput(raw []byte, label string) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, &mcpRequestError{label + " must be a JSON object"}
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, &mcpRequestError{label + " must be a JSON object"}
	}
	return obj, nil
}
func mcpTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	default:
		return true
	}
}
func mcpString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}
func mcpText(values ...any) string {
	for _, v := range values {
		if mcpTruthy(v) {
			return strings.TrimSpace(mcpString(v))
		}
	}
	return ""
}
func mcpNumber(values ...any) float64 {
	var selected any
	for _, v := range values {
		if mcpTruthy(v) {
			selected = v
			break
		}
	}
	switch x := selected.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return math.NaN()
		}
		return n
	default:
		return math.NaN()
	}
}
func mcpOptions(params map[string]any) application.Options {
	task := mcpText(params["context_task"], params["contextTaskId"])
	title := mcpText(params["task"], params["taskTitle"])
	if title == "" {
		title = "MCP orchestration"
		if task != "" {
			title = "Structured task " + task
		}
	}
	budget := mcpNumber(params["context_budget"], params["contextBudget"], float64(12000))
	if math.IsNaN(budget) || math.IsInf(budget, 0) || budget <= 0 {
		budget = 12000
	}
	maximum := int(^uint(0) >> 1)
	units := maximum
	if budget < float64(maximum) {
		units = int(budget)
	}
	preflight := "none"
	if value, ok := params["preflight"].(string); ok && value == "auto" {
		preflight = "auto"
	}
	return application.Options{Task: title, ContextTask: task, ContextBudget: units, Session: mcpText(params["sessionId"], params["session_id"]), PlanPath: mcpText(params["plan_path"], params["planPath"]), Preflight: preflight, Dispatch: "local", Mode: "dry-run", Format: "json"}
}

// Host context accepts workspace, installation, and env (string-valued overrides).
// Arguments can select workspace but cannot override host installation or env.
// Every call owns one canonical factory/store, closed before returning its result.
func (m *MCP) configuration(params, host map[string]any) (Config, error) {
	config := m.config
	var workspace any
	for _, candidate := range []any{params["workspace"], host["workspace"], config.Workspace} {
		if mcpTruthy(candidate) {
			workspace = candidate
			break
		}
	}
	root := mcpString(workspace)
	if !mcpTruthy(workspace) {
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
	if installation := host["installation"]; mcpTruthy(installation) {
		text, ok := installation.(string)
		if !ok {
			return config, &mcpRequestError{"host installation must be a string"}
		}
		config.Installation = text
	}
	if value, present := host["env"]; present {
		obj, ok := value.(map[string]any)
		if !ok {
			return config, &mcpRequestError{"host env must be a string-valued object"}
		}
		env := map[string]string{}
		for _, entry := range config.Caller.Env {
			if key, val, ok := strings.Cut(entry, "="); ok {
				env[key] = val
			}
		}
		for key, item := range obj {
			text, ok := item.(string)
			if !ok {
				return config, &mcpRequestError{"host env must be a string-valued object"}
			}
			env[key] = text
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
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(map[string]any{"content": []map[string]string{{"type": "text", "text": text}}}); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}
