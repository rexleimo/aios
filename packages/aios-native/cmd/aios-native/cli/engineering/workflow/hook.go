package workflow

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	host "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	recall "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy/recall"
)

func hook(ctx context.Context, root, installation string, options p.Value, config Config) error {
	var raw []byte
	var err error
	if config.Input != nil {
		raw, err = io.ReadAll(config.Input)
		if err != nil {
			return err
		}
	}
	payload, err := p.Parse(raw)
	if err != nil {
		payload = p.Obj()
	}
	view, err := hookView(ctx, root, installation, options, payload, true)
	if err != nil {
		return err
	}
	_, err = config.Output.Write(append(p.Bytes(view.Get("output"), 0), '\n'))
	return err
}
func hookClient(payload, env p.Value) string {
	value := strings.ToLower(p.Trim(p.First(payload.Get("client"), payload.Get("clientId"), env.Get("AIOS_HOOK_CLIENT"))))
	if value != "" {
		return value
	}
	for _, row := range []struct {
		client string
		keys   []string
	}{{"claude", []string{"CLAUDE_PROJECT_DIR"}}, {"codex", []string{"CODEX_HOME", "CODEX_THREAD_ID"}}, {"grok", []string{"GROK_HOME"}}, {"workbuddy", []string{"WORKBUDDY_HOME"}}} {
		for _, key := range row.keys {
			if env.Get(key).Truthy() {
				return row.client
			}
		}
	}
	return "claude"
}
func hookEnvironment() p.Value {
	env := p.Obj()
	for _, key := range []string{"AIOS_HOOK_CLIENT", "CLAUDE_PROJECT_DIR", "CODEX_HOME", "CODEX_THREAD_ID", "GROK_HOME", "WORKBUDDY_HOME"} {
		env.Set(key, p.Str(os.Getenv(key)))
	}
	return env
}
func hookView(ctx context.Context, root, installation string, options, payload p.Value, includeRecall bool) (p.Value, error) {
	if cwd := p.S(payload.Get("cwd")); filepath.IsAbs(cwd) {
		root = cwd
	}
	client := p.S(options.Get("client"))
	if client == "" || client == "all" {
		env := options.Get("env")
		if env.Kind == p.Missing {
			env = hookEnvironment()
		}
		client = hookClient(payload, env)
	}
	h, err := host.Default(root, installation)
	if err != nil {
		return p.Value{}, err
	}
	params := p.Object("message", p.Trim(p.First(payload.Get("prompt"), payload.Get("message"))), "client", client, "sessionId", p.Trim(p.First(payload.Get("sessionId"), payload.Get("session_id"), payload.Get("session").Get("id"))), "explicitIntent", p.Or(payload.Get("explicitIntent"), nil), "policyMode", p.First(payload.Get("policyMode"), payload.Get("policy_mode"), p.Str(os.Getenv("AIOS_WORKFLOW_POLICY_MODE"))), "source", "auto-gate")
	if declared := payload.Get("reviewDeclaration"); declared.Kind != p.Missing {
		params.Set("reviewDeclaration", declared)
	}
	result, err := h.Plan(ctx, host.PlanOperation{Kind: "auto-gate", Parameters: p.Bytes(params, 0)})
	if err != nil {
		return p.Value{}, err
	}
	value, err := p.Parse(result)
	if err != nil {
		return p.Value{}, err
	}
	additional := p.S(value.Get("injection"))
	recalled := recall.Result{}
	if includeRecall {
		recalled = recall.Collect(ctx, recall.Request{Root: root, Agent: client, SessionID: p.S(params.Get("sessionId")), WorkspaceCwd: root, Message: p.S(p.First(payload.Get("prompt"), payload.Get("message"))), Decision: value.Get("decision")})
	}
	if recalled.Block != "" {
		if additional != "" {
			additional += "\n"
		}
		additional += recalled.Block + "\n" + recall.Declaration()
	}
	output := p.Object("hookSpecificOutput", p.Object("hookEventName", "UserPromptSubmit", "additionalContext", additional), "additionalContext", additional)
	for _, key := range []string{"decision", "policy", "plan", "capabilityActivation", "capabilityCommand", "created"} {
		output.Set(key, value.Get(key))
	}
	return p.Object("exitCode", 0, "output", output, "directive", value, "client", client), nil
}
