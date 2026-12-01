package adapters

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
)

func (m Memo) Recall(ctx context.Context, o turn.Options, workflow turn.WorkflowView) (string, error) {
	if workflow.Disposition == "noop" {
		return "", nil
	}
	data, err := m.data()
	if err != nil {
		return "", err
	}
	query := compact(o.Prompt)
	if query == "" {
		return "", nil
	}
	u, err := icu.NewWithDirectory(m.Env["AIOS_ICU_LIBRARY_DIR"])
	if err != nil {
		return "", err
	}
	defer u.Close()
	queries := []string{query}
	words, err := u.Words(u.Lower(query))
	if err != nil {
		return "", err
	}
	selected := []string{}
	seen := map[string]bool{}
	for _, word := range words {
		if len([]rune(word)) >= 2 && !seen[word] {
			selected = append(selected, word)
			seen[word] = true
		}
	}
	if len(selected) > 0 {
		queries = append(queries, strings.Join(selected, " "))
	}
	tokens, err := recall.TokenizeForMatch(query)
	if err != nil {
		return "", err
	}
	if len(tokens) > 0 {
		queries = append(queries, strings.Join(tokens, " "))
	}
	unique := []string{}
	seen = map[string]bool{}
	for _, candidate := range queries {
		if candidate != "" && !seen[candidate] {
			unique = append(unique, candidate)
			seen[candidate] = true
		}
	}
	rows := []recall.Result{}
	for _, candidate := range unique {
		rows, err = recall.Search(ctx, data, recall.Options{Query: candidate, Limit: 6, Sources: []string{"memory", "contextdb", "plans"}, Agent: o.Agent, ExcludeSessionID: o.Session})
		if err != nil {
			return "", err
		}
		if len(rows) > 0 {
			break
		}
	}
	if len(rows) == 0 {
		return "", nil
	}
	lines := []string{"## AIOS RECALL", "status: completed", "sources: memory, contextdb, plans", fmt.Sprintf("hits: %d", len(rows)), "contextdb: searched"}
	for _, row := range rows {
		title := row.Title
		if title == "" {
			title = row.EventID
		}
		if title == "" {
			title = row.Source
		}
		location := row.Path
		if location == "" {
			location = row.EventID
		}
		suffix := ""
		if location != "" && location != title {
			suffix = " (" + recallClip(location, 100) + ")"
		}
		lines = append(lines, "- ["+row.Source+"] "+recallClip(title, 260)+suffix+": "+recallClip(row.Text, 260))
	}
	lines = append(lines, graphBlock(ctx, o.Workspace, query)...)
	ids := []string{}
	for _, row := range rows {
		if row.Source == "memory" && strings.HasPrefix(row.EventID, "memo:") {
			ids = append(ids, row.EventID)
		}
	}
	_ = recall.RecordFeedback(ctx, data, recall.FeedbackInput{Signal: "impression", EventIDs: ids, Query: query, SessionID: o.Session, Agent: o.Agent})
	block := strings.Join(lines, "\n") + "\n"
	return turn.Slice(block, 2000), nil
}
func recallClip(value string, n int) string {
	value = compact(value)
	if len(turn.Slice(value, n)) == len(value) {
		return value
	}
	return strings.TrimSpace(turn.Slice(value, n-1)) + "..."
}
func graphBlock(ctx context.Context, workspace, query string) []string {
	file := filepath.Join(workspace, ".code-review-graph", "graph.db")
	if _, err := os.Stat(file); err != nil {
		return []string{"ccrg: unavailable", "- reason: graph-not-installed"}
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(file)+"?mode=ro")
	if err != nil {
		return []string{"ccrg: skipped", "- reason: " + recallClip(err.Error(), 120)}
	}
	defer db.Close()
	count := 0
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) AS n FROM nodes").Scan(&count)
	return []string{"ccrg: queried", fmt.Sprintf("- nodes=%d updated=", count)}
}
