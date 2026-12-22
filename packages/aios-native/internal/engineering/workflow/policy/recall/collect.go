// Package recall assembles the source hook projection through canonical Go memory owners.
package recall

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	handoffpkg "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/handoff"
	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	search "github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

type Request struct {
	Root, Message, SessionID, Agent string
	WorkspaceCwd                    string
	Decision                        p.Value
	DeferGraph                      bool
}
type Result struct {
	Text, Block, Status, Reason string
	Hits                        int
	Rows                        []search.Result
	Graph                       p.Value
}

func compact(value string) string {
	return strings.Join(strings.Fields(value), " ")
}
func clip(value string, maximum int) string {
	value = compact(value)
	runes := []rune(value)
	if len(runes) <= maximum {
		return value
	}
	return strings.TrimRightFunc(string(runes[:max(0, maximum-1)]), unicode.IsSpace) + "..."
}
func Queries(raw string) ([]string, error) {
	raw = compact(raw)
	if raw == "" {
		return nil, nil
	}
	out := []string{raw}
	seen := map[string]bool{raw: true}
	add := func(value string) {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	segmenter, err := icu.New()
	if err != nil {
		return nil, err
	}
	defer segmenter.Close()
	lower := strings.ToLower(raw)
	segments, err := segmenter.Words(lower)
	if err != nil {
		return nil, err
	}
	words := []string{}
	unique := map[string]bool{}
	for _, word := range segments {
		if utf8.RuneCountInString(word) >= 2 && !unique[word] {
			unique[word] = true
			words = append(words, word)
		}
	}
	add(strings.Join(words, " "))
	tokens, err := search.TokenizeForMatch(lower)
	if err != nil {
		return nil, err
	}
	add(strings.Join(tokens, " "))
	return out, nil
}
func Collect(ctx context.Context, input Request) Result {
	result := Result{Status: "skipped", Reason: "policy-noop"}
	if input.Root == "" || input.Decision.Nullish() || p.S(input.Decision.Get("disposition")) == "noop" || !input.Decision.Get("disposition").Truthy() && !input.Decision.Get("continuation").Truthy() {
		if input.Root == "" {
			result.Reason = "missing-root"
		}
		return result
	}
	query := compact(input.Message)
	result.Status, result.Reason = "completed", ""
	if query == "" {
		result.Status, result.Reason = "skipped", "empty-query"
	} else {
		data, err := store.Open(store.Config{Workspace: input.Root})
		queries := []string{}
		if err == nil {
			queries, err = Queries(query)
		}
		if err == nil {
			for _, candidate := range queries {
				result.Rows, err = search.Search(ctx, data, search.Options{Query: candidate, Limit: 6, Sources: []string{"memory", "contextdb", "plans"}, Agent: input.Agent, ExcludeSessionID: input.SessionID})
				if err != nil || len(result.Rows) > 0 {
					break
				}
			}
		}
		if err != nil {
			result.Status, result.Reason = "error", clip(err.Error(), 160)
		} else if len(result.Rows) == 0 && len(queries) > 1 {
			result.Reason = fmt.Sprintf("no-hit-after-%d-queries", len(queries))
		}
	}
	result.Hits = len(result.Rows)
	lines := []string{"## AIOS RECALL", "status: " + result.Status}
	if result.Reason != "" {
		lines = append(lines, "reason: "+result.Reason)
	}
	lines = append(lines, "sources: memory, contextdb, plans", fmt.Sprintf("hits: %d", result.Hits))
	if result.Hits > 0 {
		lines = append(lines, "contextdb: searched")
		for _, row := range result.Rows {
			source, title, location := row.Source, row.Title, row.Path
			if source == "" {
				source = row.Kind
			}
			if source == "" {
				source = "hit"
			}
			if title == "" {
				title = row.EventID
			}
			if title == "" {
				title = source
			}
			if location == "" {
				location = row.EventID
			}
			suffix := ""
			if location != "" && location != title {
				suffix = " (" + clip(location, 100) + ")"
			}
			text := row.Text
			if row.TextUTF16 != nil {
				text = string(utf16.Decode(row.TextUTF16))
			}
			lines = append(lines, "- ["+source+"] "+clip(title, 260)+suffix+": "+clip(text, 260))
		}
	} else if result.Status == "error" || result.Status == "skipped" {
		lines = append(lines, "contextdb: skipped ("+result.Reason+")")
	} else {
		lines = append(lines, "contextdb: no hits under current budget")
	}
	if input.DeferGraph {
		result.Graph = p.Obj()
	} else {
		result.Graph = QueryGraph(ctx, input.Root, query)
		lines = append(lines, graphLines(result.Graph)...)
	}
	if handoffBlock := claimHandoff(ctx, input); handoffBlock != "" {
		lines = append(lines, "", handoffBlock)
	}
	result.Block = strings.Join(lines, "\n") + "\n"
	if result.Hits > 0 {
		result.Text = result.Block
		if !input.DeferGraph {
			impressions(input, result.Rows, query)
		}
	}
	return result
}
func Declaration() string {
	return "\n## AIOS MEMORY DECLARATION\nWhen you finish, append a single trailing line declaring what this turn\nproduced, so project memory can be updated accurately. The model that wrote\nthis reply is the only one who knows the truth — do not let a fallback guess.\nFormat (exactly one block, at the very end of your reply):\n  <!--memory: verified=yes|no, useful=<eventId1,eventId2>, conclusion=<one-line takeaway> -->\n- verified=yes only when this turn produced a confirmed, durable fact\n  (e.g. a fix you ran and verified, a root cause you established).\n- useful: list the recalled eventIds above that you actually referenced. Omit if none.\n- conclusion: one line capturing the takeaway; omit if nothing durable.\n"
}

// claimHandoff follows the existing handoff injection path: a new session
// claim-once takes ownership of the newest matching open packet. Sessions that
// lose the CAS or find no open packet receive nothing.
func claimHandoff(ctx context.Context, input Request) string {
	if input.Root == "" || strings.TrimSpace(input.SessionID) == "" {
		return ""
	}
	data, err := contextstore.Open(contextstore.Config{Workspace: input.Root})
	if err != nil {
		return ""
	}
	defer data.Close()
	packet, won, err := handoffpkg.ClaimLatest(data.Root, input.SessionID, input.WorkspaceCwd)
	if err != nil || !won {
		return ""
	}
	rendered := handoffpkg.Render(packet)
	if rendered == "" {
		return ""
	}
	from := ""
	if value, ok := packet["fromSessionId"].(string); ok {
		from = value
	}
	title := "## AIOS HANDOFF"
	if from != "" {
		title += " from " + from
	}
	return title + "\n" + rendered
}
