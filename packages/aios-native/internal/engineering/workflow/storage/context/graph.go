package context

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	_ "modernc.org/sqlite"
)

type candidate struct {
	ref, reason, source, relation string
	score                         int
}
type node struct {
	name, ref string
	test      bool
}

func (c Candidates) graph(targets j.Value) ([]candidate, j.Value) {
	relative := ".code-review-graph/graph.db"
	unavailable := func(reason string) ([]candidate, j.Value) {
		return nil, p.Object("status", "unavailable", "reason", reason, "databasePath", relative)
	}
	filename := c.Store.Path(relative)
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		return unavailable("codemap_not_built")
	}
	db, err := sql.Open("sqlite", filepath.ToSlash(filename)+"?mode=ro")
	if err != nil {
		return unavailable("codemap_unreadable")
	}
	defer db.Close()
	rows, err := db.Query("SELECT qualified_name, file_path, kind, is_test FROM nodes")
	if err != nil {
		return unavailable("codemap_unreadable")
	}
	nodes := map[string]node{}
	targetRefs := map[string]bool{}
	for _, x := range targets.Items {
		targetRefs[x.Text] = true
	}
	names := []string{}
	targetNames := map[string]bool{}
	for rows.Next() {
		var name, raw, kind string
		var test int
		if rows.Scan(&name, &raw, &kind, &test) != nil {
			rows.Close()
			return unavailable("codemap_unreadable")
		}
		ref := c.ref(raw)
		if filepath.IsAbs(raw) && contained(c.Store.RootPath(), raw) {
			rel, _ := filepath.Rel(c.Store.RootPath(), raw)
			ref = filepath.ToSlash(rel)
		}
		nodes[name] = node{name, ref, test != 0}
		if targetRefs[ref] {
			names = append(names, name)
			targetNames[name] = true
		}
	}
	if rows.Err() != nil {
		rows.Close()
		return unavailable("codemap_unreadable")
	}
	rows.Close()
	updated := ""
	_ = db.QueryRow("SELECT value FROM metadata WHERE key = 'last_updated'").Scan(&updated)
	if len(names) == 0 {
		return nil, p.Object("status", "available_no_target_nodes", "databasePath", relative, "updatedAt", updated)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(names)), ",")
	args := []any{}
	for i := 0; i < 2; i++ {
		for _, name := range names {
			args = append(args, name)
		}
	}
	edges, err := db.Query("SELECT kind, source_qualified, target_qualified FROM edges WHERE source_qualified IN ("+placeholders+") OR target_qualified IN ("+placeholders+")", args...)
	if err != nil {
		return unavailable("codemap_unreadable")
	}
	defer edges.Close()
	out := []candidate{}
	for edges.Next() {
		var kind, sourceName, targetName string
		if edges.Scan(&kind, &sourceName, &targetName) != nil {
			return unavailable("codemap_unreadable")
		}
		source, sourceOK := nodes[sourceName]
		target, targetOK := nodes[targetName]
		sourceTarget, targetTarget := targetNames[sourceName], targetNames[targetName]
		if !sourceOK || !targetOK || !sourceTarget && !targetTarget {
			continue
		}
		kind = strings.ToUpper(kind)
		switch {
		case kind == "TESTED_BY":
			test := target
			if source.test {
				test = source
			} else if target.test {
				test = target
			} else if targetTarget {
				test = source
			}
			out = append(out, candidate{test.ref, "Codemap test coverage for declared target", "codemap", "tests_for", 90})
		case kind == "CALLS" && targetTarget:
			out = append(out, candidate{source.ref, "Codemap caller of declared target", "codemap", "callers_of", 80})
		case (kind == "CALLS" || kind == "IMPORTS_FROM") && sourceTarget:
			relation, reason := "callees_of", "Codemap callee of declared target"
			if kind == "IMPORTS_FROM" {
				relation, reason = "imports_from", "Codemap imported dependency of declared target"
			}
			out = append(out, candidate{target.ref, reason, "codemap", relation, 70})
		}
	}
	if edges.Err() != nil {
		return unavailable("codemap_unreadable")
	}
	return out, p.Object("status", "available", "databasePath", relative, "updatedAt", updated, "matchedTargetNodes", len(names))
}
func (c Candidates) derive(targets j.Value, limit int) (j.Value, j.Value, error) {
	byRef := map[string]candidate{}
	add := func(x candidate) {
		if x.ref == "" || !c.readable(x.ref) {
			return
		}
		if prior, ok := byRef[x.ref]; ok && prior.score >= x.score {
			return
		}
		byRef[x.ref] = x
	}
	for _, x := range targets.Items {
		add(candidate{x.Text, "Declared task target", "target", "target", 100})
	}
	graph, metadata := c.graph(targets)
	for _, x := range graph {
		add(x)
	}
	ordered := []candidate{}
	for _, x := range byRef {
		ordered = append(ordered, x)
	}
	collator, err := icu.New()
	if err != nil {
		return j.Value{}, j.Value{}, err
	}
	defer collator.Close()
	sort.SliceStable(ordered, func(i, k int) bool {
		if ordered[i].score != ordered[k].score {
			return ordered[i].score > ordered[k].score
		}
		return collator.Compare(ordered[i].ref, ordered[k].ref) < 0
	})
	selected := map[string]bool{}
	for _, relation := range []string{"tests_for", "callers_of", "callees_of", "imports_from"} {
		for _, x := range ordered {
			if x.source == "codemap" && x.relation == relation {
				if len(selected) < limit {
					selected[x.ref] = true
				}
				break
			}
		}
	}
	for _, x := range ordered {
		if len(selected) >= limit {
			break
		}
		selected[x.ref] = true
	}
	out := j.Arr()
	for _, x := range ordered {
		if selected[x.ref] {
			out.Items = append(out.Items, p.Object("ref", x.ref, "reason", x.reason, "required", true, "verification", j.Arr(), "source", x.source, "relation", x.relation))
		}
	}
	return out, metadata, nil
}
