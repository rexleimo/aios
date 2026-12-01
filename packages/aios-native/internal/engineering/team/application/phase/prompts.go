package phase

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type BriefRequest struct {
	WorkItem, Objective, Role      string
	Prefixes, Acceptance, Upstream []string
}

// PromptMaterials keeps the agent catalogue, model-router prose and canonical
// foundation dispatch brief with their existing owners. This module renders the
// Team phase envelope and never reconstructs Memo personas or parent history.
type PromptMaterials interface {
	AgentPrompt(context.Context, string, string) (string, error)
	RoutingSection(context.Context, []byte) (string, error)
	DispatchBrief(context.Context, BriefRequest) (string, error)
}

type Prompts struct{ Materials PromptMaterials }

var _ PromptPort = Prompts{}

func trim(value string) string { return text16.TrimSpace(value) }
func refs(job dag.Job) []string {
	values := []string{}
	for _, ref := range job.Launch.WorkRefs {
		if ref = trim(ref); ref != "" {
			values = append(values, ref)
		}
	}
	return values
}

func (p Prompts) Build(ctx context.Context, plan dag.Plan, job dag.Job, phase dag.Phase, dependencies []dag.Run, binding *operations.Binding) (Prepared, error) {
	if p.Materials == nil {
		return Prepared{}, errors.New("canonical phase prompt materials/dispatch brief binding unavailable")
	}
	agent, err := p.Materials.AgentPrompt(ctx, job.Launch.Agent, job.Role)
	if err != nil {
		return Prepared{}, err
	}
	routing := ""
	if len(job.Launch.ModelRouting) > 0 && string(job.Launch.ModelRouting) != "null" {
		routing, err = p.Materials.RoutingSection(ctx, job.Launch.ModelRouting)
		if err != nil {
			return Prepared{}, err
		}
	}
	prefixes := dag.OwnedPrefixes(phase, job)
	workRefs := refs(job)
	objective := trim(phase.Responsibility)
	if objective == "" {
		objective = trim(plan.Title)
	}
	if objective == "" {
		id := trim(job.ID)
		if id == "" {
			id = "unassigned"
		}
		objective = "job " + id
	}
	brief, err := p.Materials.DispatchBrief(ctx, BriefRequest{WorkItem: trim(job.ID), Objective: objective, Role: trim(job.Role), Prefixes: prefixes, Acceptance: phase.Acceptance, Upstream: workRefs})
	if err != nil {
		return Prepared{}, err
	}
	contextValue := j.Obj()
	if len(plan.ExecutionContext) > 0 {
		contextValue, err = j.Parse(plan.ExecutionContext)
		if err != nil {
			return Prepared{}, err
		}
	}
	delivery := trim(contextValue.Get("text").Text)
	first := "You are a role-based subagent for AIOS orchestrations."
	if agent != "" {
		first = groupchat.StripOutputContract(agent)
	}
	system := []string{first, "", groupchat.HandoffContract(trim(job.Role), trim(job.Launch.Target)), ""}
	if routing != "" {
		system = append(system, routing, "Use the routed model/protocol for this job; record any mismatch as a blocker.", "")
	}
	system = append(system, "Runtime Notes", "- jobId="+trim(job.ID), "- taskTitle="+trim(plan.Title))
	if trim(plan.Context) != "" {
		system = append(system, "- contextSummary="+trim(plan.Context))
	}
	if delivery != "" {
		receipt := trim(contextValue.Get("receiptRef").Text)
		if receipt == "" {
			receipt = "present"
		}
		system = append(system, "- executionContextDelivery="+receipt)
	}
	if len(workRefs) > 0 {
		system = append(system, "- workItemRefs="+strings.Join(workRefs, ", "))
	}
	if joined := strings.Join(prefixes, ", "); trim(joined) != "" {
		system = append(system, "- ownedPathPrefixes="+joined)
	}
	if binding != nil && binding.WorkItem != "" {
		system = append(system, "- rexWorkItem="+trim(binding.WorkItem))
		if binding.Capability != "" {
			system = append(system, "- rexCapability="+trim(binding.Capability))
		}
		if binding.Provider != "" {
			system = append(system, "- rexProvider="+trim(binding.Provider))
		}
		system = append(system, "- Limit edits to ownedPathPrefixes; read related dependencies within existing access permissions. Do not advance another work item's Rex command.")
	}
	system = append(system, "")
	user := []string{"# Orchestration Phase", "jobId: " + trim(job.ID), "role: " + trim(job.Role), "taskTitle: " + trim(plan.Title)}
	if binding != nil && binding.WorkItem != "" {
		user = append(user, "rexWorkItem: "+trim(binding.WorkItem), "rexActivation: "+trim(binding.Activation))
	}
	prefixJSON, err := text16.Marshal(prefixes)
	if err != nil {
		return Prepared{}, err
	}
	user = append(user, "", "## Responsibility", trim(phase.Label)+": "+trim(phase.Responsibility), "", "## Ownership")
	ownership := trim(phase.Ownership)
	if ownership == "" {
		ownership = "(none)"
	}
	user = append(user, ownership, "", "## File Policy", fmt.Sprintf("canEditFiles: %t", phase.Editable), "ownedPathPrefixes: "+string(prefixJSON), "", "## Upstream Handoffs")
	upstream := []string{}
	for _, run := range dependencies {
		if run.Output.Payload == nil {
			continue
		}
		raw, err := text16.Marshal(run.Output.Payload)
		if err != nil {
			return Prepared{}, err
		}
		upstream = append(upstream, fmt.Sprintf("- upstream[%d]: %s", len(upstream)+1, raw))
	}
	if len(upstream) == 0 {
		upstream = append(upstream, "(none)")
	}
	user = append(user, strings.Join(upstream, "\n"), "")
	if len(workRefs) > 0 {
		user = append(user, "## Decomposed Work Items")
		items := map[string]dag.WorkItem{}
		for _, item := range plan.WorkItems {
			if id := trim(item.ID); id != "" {
				items[id] = item
			}
		}
		for _, ref := range workRefs {
			item, ok := items[ref]
			if !ok {
				user = append(user, "- "+ref)
				continue
			}
			summary, kind := trim(item.Summary), trim(item.Type)
			if summary == "" {
				summary = trim(item.Title)
			}
			if kind == "" {
				kind = "general"
			}
			user = append(user, "- ["+kind+"] "+ref+": "+summary)
		}
		user = append(user, "")
	}
	if delivery != "" {
		user = append(user, "## Orchestrator-Delivered Context", "Use this delivery to perform the task. Do not copy raw delivered source text into the JSON handoff; refer to its ref/hash and summarize only necessary findings.", delivery, "")
	}
	user = append(user, brief, "", "## Deliverable", "- Summarize concrete findings.", "- If you touched files, list them in `filesTouched` (relative paths).", "- If blocked or need input, set `status` to `blocked` or `needs-input` and explain in `openQuestions`.", "- Otherwise set `status` to `completed`.", "- Complete the assigned objective and acceptance checks, including review, diagnosis or verification when no code changes are needed. Return a no-op only when evidence shows the assigned work is already satisfied.", "- If the next step is manual, environment-specific, or external, report it in `openQuestions`/`recommendations` without waiting for it to happen.", "- Run checks needed for the assigned task even when no files were edited; keep investigation and verification proportional to its scope.", "", "For the final reply, output ONLY the JSON object.", "")
	return Prepared{System: strings.Join(system, "\n"), User: strings.Join(user, "\n")}, nil
}
