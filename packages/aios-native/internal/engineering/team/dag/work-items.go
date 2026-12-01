package dag

import (
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"regexp"
	"strings"
)

var bulletPrefix = regexp.MustCompile(`^(?:[-*+]\s+|\d+[.)]\s+)`)

func shortTitle(v string) string {
	units := text16.Units(v)
	if len(units) > 72 {
		return text16.FromUnits(units[:71]) + "..."
	}
	return v
}
func pathHints(summary string) []string {
	out := []string{}
	for _, word := range strings.Fields(summary) {
		if !strings.ContainsAny(word, "/\\") {
			continue
		}
		candidate := strings.TrimLeft(word, "`\"'([{<")
		candidate = strings.TrimRight(candidate, "`\"')]} >.,;:!?")
		if strings.Contains(candidate, "://") {
			continue
		}
		candidate = strings.TrimLeft(NormalizePath(candidate), "/")
		if candidate == "" || strings.HasPrefix(candidate, "../") || strings.HasPrefix(candidate, "~/") || (len(candidate) > 2 && candidate[1] == ':' && candidate[2] == '/') {
			continue
		}
		out = append(out, candidate)
	}
	if len(out) == 0 {
		return []string{"scripts/", "mcp-server/", "docs/"}
	}
	return unique(out)
}
func NormalizeItems(items []WorkItem) []WorkItem {
	out := []WorkItem{}
	seen := map[string]bool{}
	for n, item := range items {
		item.ID = text16.TrimSpace(item.ID)
		if item.ID == "" {
			item.ID = fmt.Sprintf("wi.%d", n+1)
		}
		base := item.ID
		for suffix := 2; seen[item.ID]; suffix++ {
			item.ID = fmt.Sprintf("%s-%d", base, suffix)
		}
		seen[item.ID] = true
		item.Summary = text16.TrimSpace(item.Summary)
		item.Title = text16.TrimSpace(item.Title)
		item.Type = text16.TrimSpace(item.Type)
		item.Source = text16.TrimSpace(item.Source)
		if item.Summary == "" {
			item.Summary = item.Title
		}
		if item.Summary == "" {
			item.Summary = fmt.Sprintf("Work item %d", n+1)
		}
		if item.Title == "" {
			item.Title = shortTitle(item.Summary)
		}
		if item.Type == "" {
			item.Type = "general"
		}
		if item.Source == "" {
			item.Source = "decomposer-mvp"
		}
		item.Status = text16.RootLower(text16.TrimSpace(item.Status))
		if item.Status == "" {
			item.Status = "queued"
		}
		deps := []string{}
		for _, dep := range item.Depends {
			if dep = text16.TrimSpace(dep); dep != "" && dep != item.ID {
				deps = append(deps, dep)
			}
		}
		item.Depends = deps
		if item.Hints == nil {
			item.Hints = []string{}
		}
		item.Hints = NormalizeHints(item.Hints)
		out = append(out, item)
	}
	return out
}

func NormalizeHints(raw []string) []string {
	out := []string{}
	for _, hint := range raw {
		candidate := strings.TrimRight(strings.TrimLeft(text16.TrimSpace(hint), "`\"'([{<"), "`\"')]}>.,;:!?")
		if candidate == "" || regexp.MustCompile(`(?i)^[a-z]+://`).MatchString(candidate) {
			continue
		}
		candidate = NormalizePath(candidate)
		if candidate == "" || strings.HasPrefix(candidate, "../") || strings.HasPrefix(candidate, "~/") || regexp.MustCompile(`(?i)^[a-z]:/`).MatchString(candidate) {
			continue
		}
		out = append(out, candidate)
	}
	return unique(out)
}
func Decompose(title, context string) []WorkItem {
	context = strings.ReplaceAll(context, "\r", "\n")
	texts := []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(context, "\n") {
		line = bulletPrefix.ReplaceAllString(strings.TrimSpace(line), "")
		line = strings.ReplaceAll(line, "；", ";")
		for _, part := range strings.Split(line, ";") {
			part = strings.TrimSpace(part)
			key := strings.ToLower(part)
			if part != "" && !seen[key] {
				seen[key] = true
				texts = append(texts, part)
			}
			if len(texts) >= 4 {
				break
			}
		}
		if len(texts) >= 4 {
			break
		}
	}
	source := "planner-context"
	if len(texts) == 0 {
		title = strings.TrimSpace(title)
		if title == "" {
			title = strings.TrimSpace(context)
		}
		if title == "" {
			title = "Deliver the orchestration task safely."
		}
		texts = []string{title}
		source = "task-fallback"
	}
	out := []WorkItem{}
	for n, summary := range texts {
		out = append(out, WorkItem{ID: fmt.Sprintf("wi.%d", n+1), Title: shortTitle(summary), Summary: summary, Type: "general", Source: source, Status: "queued", Depends: []string{}, Hints: pathHints(summary)})
	}
	return out
}
