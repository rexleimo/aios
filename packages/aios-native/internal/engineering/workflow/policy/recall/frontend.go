package recall

import (
	"context"
	"encoding/json"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	search "github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"strings"
)

func Should(decision p.Value) bool {
	return (decision.Kind == p.ObjectKind || decision.Kind == p.ArrayKind) && p.S(decision.Get("disposition")) != "noop" && (decision.Get("disposition").Truthy() || decision.Get("continuation").Truthy())
}
func request(input p.Value) Request {
	return Request{Root: p.S(p.Or(input.Get("rootDir"), "")), Message: p.S(p.Or(input.Get("message"), "")), SessionID: p.S(p.Or(input.Get("sessionId"), "")), Agent: p.S(p.Or(input.Get("agent"), "")), WorkspaceCwd: p.S(p.Or(input.Get("workspaceCwd"), "")), Decision: input.Get("decision"), DeferGraph: input.Get("deferGraph").Truthy()}
}
func Frontend(ctx context.Context, operation string, input p.Value) (p.Value, error) {
	switch operation {
	case "should":
		return p.Bool(Should(input)), nil
	case "queries":
		values, err := Queries(p.S(p.Or(input, "")))
		if values == nil {
			values = []string{}
		}
		return p.From(values), err
	case "graph":
		return QueryGraph(ctx, p.S(input.Get("rootDir")), p.S(p.Or(input.Get("query"), ""))), nil
	case "collect":
		req := request(input)
		result := Collect(ctx, req)
		rows := p.Arr()
		for _, row := range result.Rows {
			raw, err := row.MarshalJSON()
			if err != nil {
				return p.Value{}, err
			}
			v, err := p.Parse(raw)
			if err != nil {
				return p.Value{}, err
			}
			rows.Items = append(rows.Items, v)
		}
		if req.Root == "" || !Should(req.Decision) {
			return p.Object("text", "", "status", "skipped", "reason", result.Reason, "hits", 0, "sources", p.Arr(), "ccrg", p.Object("status", "skipped", "reason", "policy-noop", "hits", p.Arr())), nil
		}
		return p.Object("text", result.Text, "status", result.Status, "reason", result.Reason, "hits", result.Hits, "sources", []string{"memory", "contextdb", "plans"}, "results", rows, "ccrg", result.Graph, "block", result.Block), nil
	case "complete":
		result := input.Get("result")
		graph := input.Get("ccrg")
		block := p.S(result.Get("block")) + strings.Join(graphLines(graph), "\n") + "\n"
		result.Set("ccrg", graph)
		result.Set("block", p.Str(block))
		if result.Get("hits").Number() > 0 {
			result.Set("text", p.Str(block))
			var rows []search.Result
			if err := json.Unmarshal(p.Bytes(result.Get("results"), 0), &rows); err != nil {
				return p.Value{}, err
			}
			req := request(input)
			impressions(req, rows, compact(req.Message))
		}
		return result, nil
	}
	return p.Value{}, fmt.Errorf("unknown recall projection: %s", operation)
}
