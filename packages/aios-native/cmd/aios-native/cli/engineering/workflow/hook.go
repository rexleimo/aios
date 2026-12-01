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
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func hook(ctx context.Context, root, installation string, options j.Value, config Config) error {
	var raw []byte
	var err error
	if config.Input != nil {
		raw, err = io.ReadAll(config.Input)
		if err != nil {
			return err
		}
	}
	payload, err := j.Parse(raw)
	if err != nil {
		payload = j.Obj()
	}
	view, err := hookView(ctx, root, installation, options, payload, true)
	if err != nil {
		return err
	}
	_, err = config.Output.Write(append(p.Bytes(view.Get("output"), 0), '\n'))
	return err
}
func hookClient(payload, env j.Value) string {
	value := strings.ToLower(p.Trim(j.First(payload.Get("client"), payload.Get("clientId"), env.Get("AIOS_HOOK_CLIENT"))))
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
func hookEnvironment() j.Value {
	env := j.Obj()
	for _, key := range []string{"AIOS_HOOK_CLIENT", "CLAUDE_PROJECT_DIR", "CODEX_HOME", "CODEX_THREAD_ID", "GROK_HOME", "WORKBUDDY_HOME"} {
		env.Set(key, j.Str(os.Getenv(key)))
	}
	return env
}
func hookView(ctx context.Context, root, installation string, options, payload j.Value, includeRecall bool) (j.Value, error) {
	recallRoot := root
	if cwd := p.S(payload.Get("cwd")); filepath.IsAbs(cwd) {
		root = cwd
	}
	client := p.S(options.Get("client"))
	if client == "" || client == "all" {
		env := options.Get("env")
		if env.Kind == j.Undefined {
			env = hookEnvironment()
		}
		client = hookClient(payload, env)
	}
	h, err := host.Default(root, installation)
	if err != nil {
		return j.Value{}, err
	}
	params := p.Object("message", p.Trim(j.First(payload.Get("prompt"), payload.Get("message"))), "client", client, "sessionId", p.Trim(j.First(payload.Get("sessionId"), payload.Get("session_id"), payload.Get("session").Get("id"))), "explicitIntent", p.Or(payload.Get("explicitIntent"), nil), "policyMode", j.First(payload.Get("policyMode"), payload.Get("policy_mode"), j.Str(os.Getenv("AIOS_WORKFLOW_POLICY_MODE"))), "source", "auto-gate")
	result, err := h.Plan(ctx, host.PlanOperation{Kind: "auto-gate", Parameters: p.Bytes(params, 0)})
	if err != nil {
		return j.Value{}, err
	}
	value, err := j.Parse(result)
	if err != nil {
		return j.Value{}, err
	}
	additional := p.S(value.Get("injection"))
	recalled := recall.Result{}
	if includeRecall {
		recalled = recall.Collect(ctx, recall.Request{Root: recallRoot, Message: p.S(j.First(payload.Get("prompt"), payload.Get("message"))), Decision: value.Get("decision")})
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
