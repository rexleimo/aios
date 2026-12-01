package recall

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	_ "modernc.org/sqlite"
)

func QueryGraph(ctx context.Context, root, query string) j.Value {
	filename := filepath.Join(root, ".code-review-graph", "graph.db")
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		return p.Object("status", "unavailable", "reason", "graph-not-installed", "hits", j.Arr())
	}
	db, err := sql.Open("sqlite", filepath.ToSlash(filename)+"?mode=ro")
	if err != nil {
		return graphError(err)
	}
	defer db.Close()
	tokens := []string{}
	for _, token := range strings.FieldsFunc(text16.RootLower(query), func(r rune) bool { return !text16.IsLetter(r) && !text16.IsNumber(r) && r != '_' }) {
		if len(text16.Units(token)) > 2 {
			tokens = append(tokens, token)
			if len(tokens) == 4 {
				break
			}
		}
	}
	count := 0
	updated := ""
	_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM nodes").Scan(&count)
	_ = db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key = 'last_updated'").Scan(&updated)
	result := p.Object("status", "queried", "nodeCount", count, "updatedAt", updated, "hits", j.Arr())
	if len(tokens) == 0 {
		return result
	}
	clauses, args := []string{}, []any{}
	for _, token := range tokens {
		clauses = append(clauses, "(LOWER(qualified_name) LIKE ? OR LOWER(file_path) LIKE ?)")
		args = append(args, "%"+token+"%", "%"+token+"%")
	}
	rows, err := db.QueryContext(ctx, "SELECT qualified_name, file_path, kind FROM nodes WHERE "+strings.Join(clauses, " OR ")+" LIMIT 6", args...)
	if err != nil {
		return graphError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, file, kind string
		if err = rows.Scan(&name, &file, &kind); err != nil {
			break
		}
		hits := result.Get("hits")
		hits.Items = append(hits.Items, p.Object("qualifiedName", name, "filePath", file, "kind", kind))
		result.Set("hits", hits)
	}
	if err != nil || rows.Err() != nil {
		if err == nil {
			err = rows.Err()
		}
		return graphError(err)
	}
	return result
}
func graphError(err error) j.Value {
	return p.Object("status", "skipped", "reason", clip(err.Error(), 120), "hits", j.Arr())
}
func graphLines(result j.Value) []string {
	lines := []string{"ccrg: " + p.S(p.Or(result.Get("status"), "skipped"))}
	if result.Get("reason").Truthy() {
		lines = append(lines, "- reason: "+clip(p.S(result.Get("reason")), 120))
	}
	if result.Get("nodeCount").Truthy() || result.Get("updatedAt").Truthy() {
		count := p.S(p.Default(result.Get("nodeCount"), "?"))
		updated := p.S(p.Or(result.Get("updatedAt"), "?"))
		lines = append(lines, fmt.Sprintf("- nodes=%s updated=%s", count, updated))
	}
	for _, hit := range p.List(result.Get("hits"))[:min(6, len(p.List(result.Get("hits"))))] {
		name := p.S(p.Or(hit.Get("qualifiedName"), p.Or(hit.Get("qualified_name"), p.Or(hit.Get("title"), "node"))))
		file := p.S(p.Or(hit.Get("filePath"), p.Or(hit.Get("file_path"), "")))
		kind := p.S(p.Or(hit.Get("kind"), "node"))
		lines = append(lines, "- ["+kind+"] "+clip(name, 260)+": "+clip(file, 260))
	}
	return lines
}
