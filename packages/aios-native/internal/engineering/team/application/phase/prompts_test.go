package phase_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
)

type sourceMaterials struct {
	agent    string
	briefs   map[string]string
	sections map[string]string
}

func (s sourceMaterials) AgentPrompt(context.Context, string, string) (string, error) {
	return s.agent, nil
}
func (s sourceMaterials) RoutingSection(_ context.Context, raw []byte) (string, error) {
	var route struct{ ModelID, Role, TaskType string }
	if err := json.Unmarshal(raw, &route); err != nil {
		return "", err
	}
	return s.sections[strings.Join([]string{route.ModelID, route.Role, route.TaskType}, "|")], nil
}
func (s sourceMaterials) DispatchBrief(_ context.Context, in phase.BriefRequest) (string, error) {
	return s.briefs[in.WorkItem], nil
}

const handoffContractBody = "Output Contract\n" +
	"For your final reply, output a single JSON object (no surrounding text) that conforms to `scripts/lib/tooling/specs/registry/agent-handoff.schema.json`.\n" +
	"Perform the task and use available tools before the final reply; the JSON-only rule applies to that reply.\n\n" +
	"Required fields:\n" +
	"- schemaVersion\n- status\n- fromRole\n- toRole\n- taskTitle\n- contextSummary\n- findings\n- filesTouched\n- openQuestions\n- recommendations\n\n" +
	"Field constraints (a handoff that breaks these is rejected at the gate):\n" +
	"- `schemaVersion` is the integer 1 — not a string like \"1.0\".\n" +
	"- `status` is exactly one of: ready, blocked, needs-input, completed.\n" +
	"- `findings`, `filesTouched`, `openQuestions`, `recommendations` are arrays of strings.\n" +
	"- Do not add fields beyond the ones listed above.\n\n"

const deliverableFooter = "## Deliverable\n" +
	"- Summarize concrete findings.\n" +
	"- If you touched files, list them in `filesTouched` (relative paths).\n" +
	"- If blocked or need input, set `status` to `blocked` or `needs-input` and explain in `openQuestions`.\n" +
	"- Otherwise set `status` to `completed`.\n" +
	"- Complete the assigned objective and acceptance checks, including review, diagnosis or verification when no code changes are needed. Return a no-op only when evidence shows the assigned work is already satisfied.\n" +
	"- If the next step is manual, environment-specific, or external, report it in `openQuestions`/`recommendations` without waiting for it to happen.\n" +
	"- Run checks needed for the assigned task even when no files were edited; keep investigation and verification proportional to its scope.\n\n" +
	"For the final reply, output ONLY the JSON object.\n"

const deliveredContextHeader = "## Orchestrator-Delivered Context\n" +
	"Use this delivery to perform the task. Do not copy raw delivered source text into the JSON handoff; refer to its ref/hash and summarize only necessary findings.\n"

func TestPhasePromptsMatchActualOriginalPublicSource(t *testing.T) {
	briefs := map[string]string{
		"phase.plan":       "## Dispatch Brief\nPlan scope and risks.",
		"phase.impl.core":  "## Dispatch Brief\nImplement core module.",
		"phase.impl.ui":    "## Dispatch Brief\nImplement UI surface.",
		"phase.review":     "## Dispatch Brief\nReview all changes.",
		"phase.security":   "## Dispatch Brief\nAudit security boundaries.",
		"phase.verify.end": "## Dispatch Brief\nVerify final state.",
	}
	sections := map[string]string{
		"claude-sonnet|planner|planning":    "## Model Routing\nmodel=claude-sonnet",
		"gemini-3-pro|security|review":      "## Model Routing\nmodel=gemini-3-pro",
		"claude-sonnet|implementer|backend": "## Model Routing\nmodel=claude-sonnet-backend",
	}
	upstreamA := &dag.Handoff{
		SchemaVersion: 1, Status: "completed", From: "planner", To: "next-phase",
		Task: "Build feature", Context: "plan ready", Findings: []string{"scoped"},
		Files: []string{}, Questions: []string{}, Recommendations: []string{},
	}
	upstreamAJSON := `{"schemaVersion":1,"status":"completed","fromRole":"planner","toRole":"next-phase","taskTitle":"Build feature","contextSummary":"plan ready","findings":["scoped"],"filesTouched":[],"openQuestions":[],"recommendations":[]}`
	upstreamB := &dag.Handoff{
		SchemaVersion: 1, Status: "completed", From: "implementer", To: "next-phase",
		Task: "Build feature", Context: "code landed", Findings: []string{"tests pass"},
		Files: []string{"src/core.go"}, Questions: []string{}, Recommendations: []string{},
	}
	upstreamBJSON := `{"schemaVersion":1,"status":"completed","fromRole":"implementer","toRole":"next-phase","taskTitle":"Build feature","contextSummary":"code landed","findings":["tests pass"],"filesTouched":["src/core.go"],"openQuestions":[],"recommendations":[]}`

	cases := []struct {
		agent    string
		plan     dag.Plan
		job      dag.Job
		ph       dag.Phase
		deps     []dag.Run
		binding  *operations.Binding
		expected phase.Prepared
	}{
		{
			agent: "# Planner\n\nScope work.\n\n## Output Contract\nremove this old contract\n\n## Extra\nKeep me.",
			plan: dag.Plan{
				Title:            "Build feature",
				Context:          "Initial context",
				ExecutionContext: []byte(`{"text":"DELIVERED-CONTEXT plan","receiptRef":"contextdb:receipt-1.json"}`),
				WorkItems:        []dag.WorkItem{{ID: "wi-1", Type: "design", Summary: "Draft architecture"}},
			},
			job: dag.Job{
				ID: "phase.plan", Role: "planner",
				Launch: dag.Launch{
					Agent:        "rex-planner",
					Target:       "next-phase",
					WorkRefs:     []string{" wi-1 ", " "},
					ModelRouting: []byte(`{"modelId":"claude-sonnet","role":"planner","taskType":"planning"}`),
				},
			},
			ph: dag.Phase{ID: "plan", Label: "Plan", Role: "planner", Responsibility: "Produce scoped plan", Ownership: "docs/plans", Editable: false},
			expected: phase.Prepared{
				System: "# Planner\n\nScope work.\n\n## Extra\nKeep me.\n\n" +
					handoffContractBody + "Set `fromRole=planner` and `toRole=next-phase`.\n\n" +
					"## Model Routing\nmodel=claude-sonnet\nUse the routed model/protocol for this job; record any mismatch as a blocker.\n\n" +
					"Runtime Notes\n- jobId=phase.plan\n- taskTitle=Build feature\n- contextSummary=Initial context\n- executionContextDelivery=contextdb:receipt-1.json\n- workItemRefs=wi-1\n",
				User: "# Orchestration Phase\njobId: phase.plan\nrole: planner\ntaskTitle: Build feature\n\n" +
					"## Responsibility\nPlan: Produce scoped plan\n\n## Ownership\ndocs/plans\n\n" +
					"## File Policy\ncanEditFiles: false\nownedPathPrefixes: []\n\n" +
					"## Upstream Handoffs\n(none)\n\n" +
					"## Decomposed Work Items\n- [design] wi-1: Draft architecture\n\n" +
					deliveredContextHeader + "DELIVERED-CONTEXT plan\n\n" +
					briefs["phase.plan"] + "\n\n" + deliverableFooter,
			},
		},
		{
			agent: "# Implementer\n\nWrite code.\n\n## Output contract\nremove this section",
			plan: dag.Plan{
				Title:            "Build feature",
				ExecutionContext: []byte(`{"text":"DELIVERED-CONTEXT impl"}`),
				WorkItems:        []dag.WorkItem{{ID: "wi-2", Title: "Core logic"}},
			},
			job: dag.Job{
				ID: "phase.impl.core", Role: "implementer",
				Launch: dag.Launch{
					Agent:        "rex-implementer",
					Editable:     true,
					WorkRefs:     []string{"wi-2"},
					Prefixes:     []string{"src/core/"},
					ModelRouting: []byte(`{"modelId":"claude-sonnet","role":"implementer","taskType":"backend"}`),
				},
			},
			ph:      dag.Phase{ID: "impl-core", Label: "Implement Core", Role: "implementer", Responsibility: "Build core", Ownership: "src/core/", Editable: true, Prefixes: []string{"src/core/"}},
			deps:    []dag.Run{{ID: "phase.plan", Output: dag.Output{Payload: upstreamA}}},
			binding: &operations.Binding{OK: true, WorkItem: "work:wi-2", Activation: "act-1", Capability: "cap-impl", Provider: "rex-implement"},
			expected: phase.Prepared{
				System: "# Implementer\n\nWrite code.\n\n" +
					handoffContractBody + "Set `fromRole=implementer` and `toRole=next-phase`.\n\n" +
					"## Model Routing\nmodel=claude-sonnet-backend\nUse the routed model/protocol for this job; record any mismatch as a blocker.\n\n" +
					"Runtime Notes\n- jobId=phase.impl.core\n- taskTitle=Build feature\n- executionContextDelivery=present\n- workItemRefs=wi-2\n- ownedPathPrefixes=src/core/\n" +
					"- rexWorkItem=work:wi-2\n- rexCapability=cap-impl\n- rexProvider=rex-implement\n- Limit edits to ownedPathPrefixes; read related dependencies within existing access permissions. Do not advance another work item's Rex command.\n",
				User: "# Orchestration Phase\njobId: phase.impl.core\nrole: implementer\ntaskTitle: Build feature\nrexWorkItem: work:wi-2\nrexActivation: act-1\n\n" +
					"## Responsibility\nImplement Core: Build core\n\n## Ownership\nsrc/core/\n\n" +
					"## File Policy\ncanEditFiles: true\nownedPathPrefixes: [\"src/core/\"]\n\n" +
					"## Upstream Handoffs\n- upstream[1]: " + upstreamAJSON + "\n\n" +
					"## Decomposed Work Items\n- [general] wi-2: Core logic\n\n" +
					deliveredContextHeader + "DELIVERED-CONTEXT impl\n\n" +
					briefs["phase.impl.core"] + "\n\n" + deliverableFooter,
			},
		},
		{
			agent: "# UI Implementer\n\nBuild views.\n\n## Output Contract\nremove this ui block",
			plan: dag.Plan{
				Title:            "Build feature",
				ExecutionContext: []byte(`{"text":"DELIVERED-CONTEXT ui","receiptRef":"contextdb:receipt-ui.json"}`),
			},
			job:     dag.Job{ID: "phase.impl.ui", Role: "implementer", Launch: dag.Launch{Editable: true, Prefixes: []string{"ui/"}}},
			ph:      dag.Phase{ID: "impl-ui", Label: "Implement UI", Role: "implementer", Responsibility: "Build UI", Ownership: "ui/", Editable: true},
			binding: &operations.Binding{OK: true, WorkItem: "work:ui", Activation: "act-ui"},
			expected: phase.Prepared{
				System: "# UI Implementer\n\nBuild views.\n\n" +
					handoffContractBody + "Set `fromRole=implementer` and `toRole=next-phase`.\n\n" +
					"Runtime Notes\n- jobId=phase.impl.ui\n- taskTitle=Build feature\n- executionContextDelivery=contextdb:receipt-ui.json\n- ownedPathPrefixes=ui/\n" +
					"- rexWorkItem=work:ui\n- Limit edits to ownedPathPrefixes; read related dependencies within existing access permissions. Do not advance another work item's Rex command.\n",
				User: "# Orchestration Phase\njobId: phase.impl.ui\nrole: implementer\ntaskTitle: Build feature\nrexWorkItem: work:ui\nrexActivation: act-ui\n\n" +
					"## Responsibility\nImplement UI: Build UI\n\n## Ownership\nui/\n\n" +
					"## File Policy\ncanEditFiles: true\nownedPathPrefixes: [\"ui/\"]\n\n" +
					"## Upstream Handoffs\n(none)\n\n" +
					deliveredContextHeader + "DELIVERED-CONTEXT ui\n\n" +
					briefs["phase.impl.ui"] + "\n\n" + deliverableFooter,
			},
		},
		{
			agent: "# Reviewer\n\nInspect diff.\n\n## Output Contract\nremove this review block",
			plan: dag.Plan{
				Title:            "Build feature",
				ExecutionContext: []byte(`{"text":"DELIVERED-CONTEXT review","receiptRef":"contextdb:receipt-rev.json"}`),
			},
			job:  dag.Job{ID: "phase.review", Role: "reviewer", Launch: dag.Launch{WorkRefs: []string{"orphan-ref"}}},
			ph:   dag.Phase{ID: "review", Label: "Review", Role: "reviewer", Responsibility: "Inspect changes", Editable: false},
			deps: []dag.Run{{ID: "phase.plan", Output: dag.Output{Payload: upstreamA}}, {ID: "phase.empty"}, {ID: "phase.impl.core", Output: dag.Output{Payload: upstreamB}}},
			expected: phase.Prepared{
				System: "# Reviewer\n\nInspect diff.\n\n" +
					handoffContractBody + "Set `fromRole=reviewer` and `toRole=next-phase`.\n\n" +
					"Runtime Notes\n- jobId=phase.review\n- taskTitle=Build feature\n- executionContextDelivery=contextdb:receipt-rev.json\n- workItemRefs=orphan-ref\n",
				User: "# Orchestration Phase\njobId: phase.review\nrole: reviewer\ntaskTitle: Build feature\n\n" +
					"## Responsibility\nReview: Inspect changes\n\n## Ownership\n(none)\n\n" +
					"## File Policy\ncanEditFiles: false\nownedPathPrefixes: []\n\n" +
					"## Upstream Handoffs\n- upstream[1]: " + upstreamAJSON + "\n- upstream[2]: " + upstreamBJSON + "\n\n" +
					"## Decomposed Work Items\n- orphan-ref\n\n" +
					deliveredContextHeader + "DELIVERED-CONTEXT review\n\n" +
					briefs["phase.review"] + "\n\n" + deliverableFooter,
			},
		},
		{
			agent: "# Security\n\nCheck boundaries.\n\n## Output Contract\nremove this security block",
			plan: dag.Plan{
				Title:            "Build feature",
				Context:          "Auth surface changed",
				ExecutionContext: []byte(`{"text":"DELIVERED-CONTEXT security","receiptRef":"contextdb:receipt-sec.json"}`),
			},
			job: dag.Job{
				ID: "phase.security", Role: "security-reviewer",
				Launch: dag.Launch{Target: "merge-gate", ModelRouting: []byte(`{"modelId":"gemini-3-pro","role":"security","taskType":"review"}`)},
			},
			ph: dag.Phase{ID: "security", Label: "Security", Role: "security-reviewer", Editable: false},
			expected: phase.Prepared{
				System: "# Security\n\nCheck boundaries.\n\n" +
					handoffContractBody + "Set `fromRole=security-reviewer` and `toRole=merge-gate`.\n\n" +
					"## Model Routing\nmodel=gemini-3-pro\nUse the routed model/protocol for this job; record any mismatch as a blocker.\n\n" +
					"Runtime Notes\n- jobId=phase.security\n- taskTitle=Build feature\n- contextSummary=Auth surface changed\n- executionContextDelivery=contextdb:receipt-sec.json\n",
				User: "# Orchestration Phase\njobId: phase.security\nrole: security-reviewer\ntaskTitle: Build feature\n\n" +
					"## Responsibility\nSecurity: \n\n## Ownership\n(none)\n\n" +
					"## File Policy\ncanEditFiles: false\nownedPathPrefixes: []\n\n" +
					"## Upstream Handoffs\n(none)\n\n" +
					deliveredContextHeader + "DELIVERED-CONTEXT security\n\n" +
					briefs["phase.security"] + "\n\n" + deliverableFooter,
			},
		},
		{
			agent: "",
			plan: dag.Plan{
				ExecutionContext: []byte(`{"text":"DELIVERED-CONTEXT verify"}`),
			},
			job:  dag.Job{ID: "phase.verify.end", Role: "reviewer", Launch: dag.Launch{Target: "complete"}},
			ph:   dag.Phase{ID: "verify", Label: "Verify", Role: "reviewer", Editable: false},
			deps: []dag.Run{{ID: "phase.impl.core", Output: dag.Output{Payload: upstreamB}}},
			expected: phase.Prepared{
				System: "You are a role-based subagent for AIOS orchestrations.\n\n" +
					handoffContractBody + "Set `fromRole=reviewer` and `toRole=complete`.\n\n" +
					"Runtime Notes\n- jobId=phase.verify.end\n- taskTitle=\n- executionContextDelivery=present\n",
				User: "# Orchestration Phase\njobId: phase.verify.end\nrole: reviewer\ntaskTitle: \n\n" +
					"## Responsibility\nVerify: \n\n## Ownership\n(none)\n\n" +
					"## File Policy\ncanEditFiles: false\nownedPathPrefixes: []\n\n" +
					"## Upstream Handoffs\n- upstream[1]: " + upstreamBJSON + "\n\n" +
					deliveredContextHeader + "DELIVERED-CONTEXT verify\n\n" +
					briefs["phase.verify.end"] + "\n\n" + deliverableFooter,
			},
		},
	}
	if len(cases) != 6 {
		t.Fatal("six phase cases required")
	}
	for _, c := range cases {
		t.Run(c.job.ID, func(t *testing.T) {
			actual, err := (phase.Prompts{Materials: sourceMaterials{agent: c.agent, briefs: briefs, sections: sections}}).Build(context.Background(), c.plan, c.job, c.ph, c.deps, c.binding)
			if err != nil {
				t.Fatal(err)
			}
			for _, pair := range []struct{ name, actual, expected string }{{"system", actual.System, c.expected.System}, {"user", actual.User, c.expected.User}} {
				if pair.actual != pair.expected {
					i := 0
					for i < len(pair.actual) && i < len(pair.expected) && pair.actual[i] == pair.expected[i] {
						i++
					}
					t.Fatalf("%s byte mismatch at %d\nactual=%q\nwant=%q", pair.name, i, pair.actual[max(0, i-50):min(len(pair.actual), i+200)], pair.expected[max(0, i-50):min(len(pair.expected), i+200)])
				}
			}
			if strings.Contains(actual.System, "remove this") || !strings.Contains(actual.User, "DELIVERED-CONTEXT") {
				t.Fatal("contract stripping or delivered context lost")
			}
		})
	}
}
