package catalogue

import (
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"strings"
)

func Prepare(command j.Value, root, evidenceRoot, directive, userRequest string) (j.Value, error) {
	if p.S(command.Get("provider").Get("kind")) != "agent" {
		return j.Value{}, fmt.Errorf("prepareAiosAgentProviderExecution requires an Agent Provider Command")
	}
	binding, err := provider.Bind(command.Get("provider"), command.Get("triggerEvidenceRefs"))
	if err != nil {
		return j.Value{}, err
	}
	catalogue, err := Build(root, evidenceRoot)
	if err != nil {
		return j.Value{}, err
	}
	agent := p.Of(nil)
	for _, item := range catalogue.Get("agents").Items {
		if p.S(item.Get("agentId")) == p.S(binding.Get("id")) {
			agent = item
			break
		}
	}
	id := p.S(binding.Get("id"))
	if agent.Nullish() {
		return j.Value{}, fmt.Errorf("unknown AIOS Agent Provider: %s", id)
	}
	if p.S(agent.Get("role")) != p.S(binding.Get("role")) {
		return j.Value{}, fmt.Errorf("Agent Provider role mismatch: %s is %s, command requires %s", id, p.S(agent.Get("role")), p.S(binding.Get("role")))
	}
	if !agent.Get("workflowEnabled").Bool {
		blockers := []string{}
		for _, x := range p.List(agent.Get("blockers")) {
			blockers = append(blockers, p.S(x))
		}
		return j.Value{}, fmt.Errorf("Agent Provider %s is not workflow-enabled: %s", id, strings.Join(blockers, "; "))
	}
	cards, _, err := Load(root)
	if err != nil {
		return j.Value{}, err
	}
	roleCard := p.S(cards.Get(id).Get("systemPrompt"))
	if roleCard == "" {
		return j.Value{}, fmt.Errorf("missing canonical Agent role card: %s", id)
	}
	command.Set("provider", binding)
	template := p.Object("schemaVersion", 1, "agentId", binding.Get("id"), "role", binding.Get("role"), "status", "pass", "findings", j.Arr(j.Str("具体发现，包含文件路径或命令名")), "blockers", j.Arr(), "evidenceRefs", j.Arr(j.Str("真实存在的 artifact、command 或 evidence 引用")), "filesReviewed", j.Arr(j.Str("实际审查的文件路径")), "recommendedNextSteps", j.Arr(j.Str("建议的下一步；不得自行调用下一个 Provider")))
	lines := []string{"## AIOS AGENT PROVIDER", "你只执行下面这一条 rex Command；不得重新路由 Capability，也不得调用下一个 Provider。", "current-command: " + string(p.Bytes(command, 0)), "required-handoff: " + string(p.Bytes(template, 0)), "## Canonical role card", roleCard}
	if directive != "" {
		lines = append(lines, "\n## Workflow directive\n"+p.Trim(j.Str(directive)))
	}
	if userRequest != "" {
		lines = append(lines, "\n## User request\n"+p.Trim(j.Str(userRequest)))
	}
	return p.Object("command", command, "agent", agent, "roleCard", roleCard, "prompt", strings.Join(lines, "\n")+"\n"), nil
}
