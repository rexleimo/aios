package reporting

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func candidateSkillPath(root, skill string) string {
	if root == "" {
		return ".codex/skills/" + skill + "/SKILL.md"
	}
	selected := filepath.Join(root, ".codex", "skills", skill, "SKILL.md")
	for _, client := range []string{".codex", ".claude", ".gemini", ".opencode", ".agents"} {
		candidate := filepath.Join(root, client, "skills", skill, "SKILL.md")
		if _, err := os.Stat(candidate); err == nil {
			selected = candidate
			break
		}
	}
	relative, err := filepath.Rel(root, selected)
	if err != nil || relative == "" {
		relative = selected
	}
	return filepath.ToSlash(relative)
}

// CandidateTemplate renders a manual review document. It never applies the
// displayed patch or promotes a candidate into a skill or a memo record.
func CandidateTemplate(state, options p.Value) string {
	items := CandidateItems(state, options)
	session := candidateText(state.Get("selection").Get("sessionId"), trim(state.Get("session").Get("sessionId")))
	stamp := candidateText(options.Get("generatedAt"), time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
	lines := []string{"# Skill Candidate Patch Templates", "", "- generatedAt: " + stamp, "- sessionId: " + candidateText(p.Str(session), "(none)"), fmt.Sprintf("- candidateCount: %d", len(items)), ""}
	if len(items) == 0 {
		return strings.Join(append(lines, "No skill-candidate artifacts were available for patch-template export."), "\n")
	}
	for index, candidate := range items {
		skill, scope := candidateText(candidate.Get("skillId"), "unknown-skill"), candidateText(candidate.Get("scope"), "general")
		failure, lesson := candidateText(candidate.Get("failureClass"), "unknown"), candidateText(candidate.Get("lessonKind"), "unknown")
		count := integer(candidate.Get("lessonCount"), 0)
		if count != "0" {
			lesson += " x" + count
		}
		hint := candidateClip(candidate.Get("patchHint"), 200, "…")
		if hint == "" {
			hint = "TODO: add manual guidance derived from hindsight evidence."
		}
		draft, artifact := candidateText(candidate.Get("sourceDraftTargetId"), "(missing)"), candidateText(candidate.Get("artifactPath"), "(missing)")
		skillPath := candidateSkillPath(trim(options.Get("rootDir")), skill)
		lines = append(lines, fmt.Sprintf("## Candidate %d: %s / %s", index+1, skill, failure), "- scope: "+scope, "- lesson: "+lesson, "- sourceDraftTargetId: "+draft, "- artifactPath: "+artifact, "- suggestedSkillFile: "+skillPath, "- patchHint: "+hint, "", "```diff", "*** Begin Patch", "*** Update File: "+skillPath, "@@", "+## Candidate: "+failure+" ("+scope+") [manual-review]", "+- Trigger: "+lesson, "+- Patch hint: "+hint, "+- Evidence artifact: "+artifact, "+- Source draft target: "+draft, "+- Session: "+candidateText(p.Str(session), "(missing)"), "*** End Patch", "```")
		if index < len(items)-1 {
			lines = append(lines, "")
		}
	}
	return strings.Join(lines, "\n")
}
