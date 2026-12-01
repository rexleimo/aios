package groupchat

import (
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"regexp"
	"strings"
)

type PromptInput struct {
	Role, Task, Context, Delivered string
	Items                          []dag.WorkItem
}

func speakerPrompt(r Request, systemInput SystemInput, items []dag.WorkItem, delivered string) (string, string) {
	history := []Entry{}
	if r.History != nil {
		history = r.History.Entries()
	}
	system := SystemPrompt(systemInput)
	conversation := ConversationPrompt(history, r.Role, r.Speaker)
	role := RolePrompt(PromptInput{Role: r.Role, Task: r.Task, Context: r.Context, Delivered: delivered, Items: items})
	return system, system + "\n\n" + conversation + "\n" + role + "\n\nFor the final reply, output ONLY the JSON handoff object."
}

func RolePrompt(in PromptInput) string {
	task := text16.TrimSpace(in.Task)
	if task == "" {
		task = "Untitled"
	}
	lines := []string{"# Task", "taskTitle: " + task}
	if in.Context != "" {
		lines = append(lines, "contextSummary: "+text16.TrimSpace(in.Context))
	}
	lines = append(lines, "")
	if len(in.Items) > 0 {
		lines = append(lines, "## Assigned Work Items")
		for _, item := range in.Items {
			kind := text16.TrimSpace(item.Type)
			if kind == "" {
				kind = "general"
			}
			lines = append(lines, fmt.Sprintf("- [%s] %s: %s", kind, text16.TrimSpace(item.ID), text16.TrimSpace(item.Summary)))
		}
		lines = append(lines, "")
	}
	if delivery := text16.TrimSpace(in.Delivered); delivery != "" {
		lines = append(lines, "## Orchestrator-Delivered Context", "Use this delivery for the task. Do not copy raw delivered source text into the JSON handoff; summarize findings and cite ref/hash only.", delivery, "")
	}
	lines = append(lines, "## Deliverable", "- Summarize concrete findings.", "- If you touched files, list them in `filesTouched` (relative paths).", "- If blocked or need input, set `status` to `blocked` or `needs-input` and explain in `openQuestions`.", "- Otherwise set `status` to `completed`.", "- Complete the assigned objective, including review, diagnosis or verification when no code changes are needed. Return a no-op only when evidence shows the assigned work is already satisfied.", "- For the final reply, output ONLY the JSON object.", "")
	return strings.Join(lines, "\n")
}
func ConversationPrompt(history []Entry, role, speaker string) string {
	lines := []string{"## Conversation History"}
	if len(history) == 0 {
		lines = append(lines, "(no prior conversation - you are the first speaker)", "")
	} else {
		lastRound := 0
		for _, entry := range history {
			if entry.Round != lastRound {
				lastRound = entry.Round
				lines = append(lines, "", fmt.Sprintf("### Round %d", entry.Round))
			}
			h := entry.Handoff
			summary := text16.TrimSpace(h.Context)
			if summary == "" {
				summary = "(none)"
			}
			lines = append(lines, fmt.Sprintf("#### %s (%s)", entry.Speaker, entry.Role), "- Status: "+h.Status, "- Summary: "+summary)
			for _, list := range []struct {
				label     string
				items     []string
				separator string
				trim      bool
			}{{"Findings", h.Findings, "; ", true}, {"Files", h.Files, ", ", false}, {"Questions", h.Questions, "; ", true}, {"Recommendations", h.Recommendations, "; ", true}} {
				if len(list.items) == 0 {
					continue
				}
				items := append([]string{}, list.items...)
				if list.trim {
					for n := range items {
						items[n] = text16.TrimSpace(items[n])
					}
				}
				lines = append(lines, "- "+list.label+": "+strings.Join(items, list.separator))
			}
		}
		lines = append(lines, "")
	}
	if speaker == "" {
		speaker = role
	}
	lines = append(lines, "## Your Turn", fmt.Sprintf("You are speaking as **%s** (role: %s).", speaker, role), "Read the conversation history above. Based on what has been discussed and decided, perform your role.", "")
	return strings.Join(lines, "\n")
}

var outputHeading = regexp.MustCompile(`(?i)\n*##` + ecmaSpace + `*Output contract[^\n]*\n`)
var nextHeading = regexp.MustCompile(`\n##` + ecmaSpace)
var blankLines = regexp.MustCompile(`\n{3,}`)

func StripOutputContract(text string) string {
	if found := outputHeading.FindStringIndex(text); found != nil {
		end := len(text)
		if next := nextHeading.FindStringIndex(text[found[1]:]); next != nil {
			end = found[1] + next[0]
		}
		text = text[:found[0]] + "\n" + text[end:]
	}
	return text16.TrimSpace(blankLines.ReplaceAllString(text, "\n\n"))
}
func HandoffContract(role, target string) string {
	if role == "" {
		role = "unknown"
	}
	if target == "" {
		target = "next-phase"
	}
	lines := []string{"Output Contract", "For your final reply, output a single JSON object (no surrounding text) that conforms to `scripts/lib/tooling/specs/registry/agent-handoff.schema.json`.", "Perform the task and use available tools before the final reply; the JSON-only rule applies to that reply.", "", "Required fields:"}
	for _, field := range []string{"schemaVersion", "status", "fromRole", "toRole", "taskTitle", "contextSummary", "findings", "filesTouched", "openQuestions", "recommendations"} {
		lines = append(lines, "- "+field)
	}
	lines = append(lines, "", "Field constraints (a handoff that breaks these is rejected at the gate):", "- `schemaVersion` is the integer 1 — not a string like \"1.0\".", "- `status` is exactly one of: ready, blocked, needs-input, completed.", "- `findings`, `filesTouched`, `openQuestions`, `recommendations` are arrays of strings.", "- Do not add fields beyond the ones listed above.", "", fmt.Sprintf("Set `fromRole=%s` and `toRole=%s`.", role, target))
	return strings.Join(lines, "\n")
}

// SystemPrompt composes already-resolved Memo/model-router data. Those owners
// resolve persona/user/routing; this renderer does not invent or load defaults.
type SystemInput struct{ AgentPrompt, AgentRole, Target, Persona, User, Pinned, Routing string }

func SystemPrompt(in SystemInput) string {
	first := "You are a role-based subagent for AIOS orchestrations (GroupChat mode)."
	if in.AgentPrompt != "" {
		first = StripOutputContract(in.AgentPrompt)
	}
	lines := []string{first}
	for _, overlay := range []string{in.Persona, in.User} {
		if overlay != "" {
			lines = append(lines, "", text16.TrimSpace(overlay))
		}
	}
	if in.Pinned != "" {
		lines = append(lines, "", "## Role Memory (Pinned)", "Key findings from prior invocations:", "", text16.TrimSpace(in.Pinned))
	}
	if in.Routing != "" {
		lines = append(lines, "", in.Routing, "Use the routed model/protocol for this GroupChat speaker.")
	}
	lines = append(lines, "", HandoffContract(in.AgentRole, in.Target), "")
	return strings.Join(lines, "\n")
}
