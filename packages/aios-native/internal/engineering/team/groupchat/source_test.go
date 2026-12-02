package groupchat

import (
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestRoleConversationAndSystemPrompts(t *testing.T) {
	role := RolePrompt(PromptInput{
		Role:      "implementer",
		Task:      "  ",
		Context:   "  context summary  ",
		Delivered: "  source-bound delivered ref  ",
		Items: []dag.WorkItem{
			{ID: "wi.1", Type: "", Summary: "unit"},
			{ID: "wi.2", Type: "feature", Summary: "emoji 😀"},
		},
	})
	for _, want := range []string{
		"taskTitle: Untitled",
		"contextSummary: context summary",
		"- [general] wi.1: unit",
		"- [feature] wi.2: emoji 😀",
		"## Orchestrator-Delivered Context",
		"source-bound delivered ref",
		"output ONLY the JSON object.",
	} {
		if !strings.Contains(role, want) {
			t.Fatalf("RolePrompt missing %q in:\n%s", want, role)
		}
	}

	emptyConv := ConversationPrompt(nil, "reviewer", "")
	if !strings.Contains(emptyConv, "(no prior conversation - you are the first speaker)") ||
		!strings.Contains(emptyConv, "speaking as **reviewer** (role: reviewer)") {
		t.Fatalf("unexpected empty ConversationPrompt:\n%s", emptyConv)
	}

	conv := ConversationPrompt([]Entry{{
		Round:   1,
		Speaker: "lead",
		Role:    "planner",
		Handoff: dag.Handoff{
			Status:          "completed",
			Context:         "  plan ready  ",
			Findings:        []string{" a ", " b "},
			Files:           []string{"main.go"},
			Questions:       []string{" q1 "},
			Recommendations: []string{" r1 "},
		},
	}}, "implementer", "worker-1")
	for _, want := range []string{
		"### Round 1",
		"#### lead (planner)",
		"- Summary: plan ready",
		"- Findings: a; b",
		"- Files: main.go",
		"- Questions: q1",
		"- Recommendations: r1",
		"speaking as **worker-1** (role: implementer)",
	} {
		if !strings.Contains(conv, want) {
			t.Fatalf("ConversationPrompt missing %q in:\n%s", want, conv)
		}
	}

	sys := SystemPrompt(SystemInput{
		AgentPrompt: "Intro\n\n## Output Contract\nold contract\n\n## Rules\nkeep rules",
		AgentRole:   "implementer",
		Target:      "reviewer",
		Pinned:      "pinned memory",
	})
	if strings.Contains(sys, "old contract") || !strings.Contains(sys, "## Rules\nkeep rules") || !strings.Contains(sys, "pinned memory") {
		t.Fatalf("unexpected SystemPrompt:\n%s", sys)
	}
}

func TestNormalizeAndExtractHandoff(t *testing.T) {
	raw, err := p.Parse([]byte(`{"status":"completed","fromRole":"implementer","toRole":"reviewer","taskTitle":"  fix  ","contextSummary":"  done  ","findings":[" f1 ","  "],"filesTouched":["a.go"],"openQuestions":[],"recommendations":[" r1 "]}`))
	if err != nil {
		t.Fatal(err)
	}
	h := dag.NormalizeHandoff(raw)
	if h.SchemaVersion != 1 || h.Status != "completed" || h.From != "implementer" || h.To != "reviewer" ||
		h.Task != "fix" || h.Context != "done" || len(h.Findings) != 1 || h.Findings[0] != "f1" ||
		len(h.Files) != 1 || h.Files[0] != "a.go" || len(h.Recommendations) != 1 || h.Recommendations[0] != "r1" {
		t.Fatalf("unexpected normalized handoff: %+v", h)
	}

	fallback := dag.NormalizeHandoff(p.Obj(p.Field("status", p.Str("bogus"))))
	if fallback.Status != "ready" {
		t.Fatalf("invalid status should default to ready, got %q", fallback.Status)
	}

	if extractHandoff("") != nil || extractHandoff("[]") != nil || extractHandoff("{broken}") != nil {
		t.Fatal("invalid inputs should return nil")
	}
	fenced := extractHandoff("```JSON\n{\"status\":\"completed\",\"nested\":{\"x\":1}}\n```\n{\"ignored\":true}")
	if fenced == nil || fenced.Get("status").Text != "completed" || fenced.Get("nested").Get("x").Num != 1 {
		t.Fatalf("fenced extract failed: %+v", fenced)
	}
	inline := extractHandoff("prefix {\"status\":\"blocked\",\"a\":\"}\\\\\"} suffix {\"second\":true}")
	if inline == nil || inline.Get("status").Text != "blocked" {
		t.Fatalf("inline extract failed: %+v", inline)
	}
}
