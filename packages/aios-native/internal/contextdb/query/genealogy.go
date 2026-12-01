package query

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func Genealogy(ctx context.Context, s *store.Store, input R) (R, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l, err := value.NewLanguage(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer l.Close()
	g := &graph{workspace: s.WorkspaceRoot, l: l, nodes: []R{}, edges: []R{}, ids: map[string]bool{}, warnings: []string{}}
	limit, perSession := graphLimit(input["limit"], 40), graphLimit(input["eventsPerSession"], 20)
	include := input["includeEvents"] == true
	project := value.String(value.Or(input["project"], "workspace"))
	root := "project:" + project
	dbRelative, _ := filepath.Rel(s.WorkspaceRoot, s.Root)
	g.addNode(R{"id": root, "type": "project", "label": project, "summary": "ContextDB memory genealogy for " + project, "project": project, "sourcePath": filepath.ToSlash(dbRelative), "trust": 1, "risk": "none", "refs": []string{}})
	g.workspaceMemory(s.Root, project, root)
	type session struct {
		dir  string
		meta R
	}
	sessions := []session{}
	entries, _ := os.ReadDir(filepath.Join(s.Root, "sessions"))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(s.Root, "sessions", entry.Name())
		meta := g.read(filepath.Join(dir, "meta.json"))
		if !value.Truth(meta["sessionId"]) {
			continue
		}
		if value.Truth(input["project"]) && meta["project"] != input["project"] || value.Truth(input["sessionId"]) && meta["sessionId"] != input["sessionId"] {
			continue
		}
		sessions = append(sessions, session{dir, meta})
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		return l.Compare(value.String(value.Or(sessions[j].meta["updatedAt"], "")), value.String(value.Or(sessions[i].meta["updatedAt"], ""))) < 0
	})
	sessions = value.Take(sessions, limit)
	hidden, emitted := 0, 0
	for _, item := range sessions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m := item.meta
		sessionID := value.String(m["sessionId"])
		nodeID := "session:" + sessionID
		risk := statusRisk(m["status"])
		node := value.Pick(m, "sessionId", "project", "agent", "status")
		node["id"], node["type"], node["label"], node["summary"] = nodeID, "session", value.Concat(value.String(value.Field(m, "agent")), " · ", graphClip(m["goal"], 48)), m["goal"]
		node["sourcePath"], node["ts"], node["trust"], node["risk"], node["refs"], node["metadata"] = g.relative(filepath.Join(item.dir, "meta.json")), value.Or(m["updatedAt"], m["createdAt"]), statusTrust(m["status"]), risk, []string{}, R{"tags": value.Or(m["tags"], []string{})}
		g.addNode(node)
		g.edge(root, nodeID, "contains", 1, "session")
		if risk != "none" {
			g.edge(nodeID, root, "risk", 0.7, risk)
		}
		checkpoints := g.lines(filepath.Join(item.dir, "l1-checkpoints.jsonl"))
		events := g.lines(filepath.Join(item.dir, "l2-events.jsonl"))
		if include {
			hidden += max(0, len(events)-perSession)
		} else {
			hidden += len(events)
		}
		for i, cp := range checkpoints[max(0, len(checkpoints)-10):] {
			if cp == nil {
				return nil, fmt.Errorf("Cannot read properties of null (reading 'seq')")
			}
			seq := normalizedPositive(cp["seq"], max(1, len(checkpoints)-min(10, len(checkpoints))+i+1))
			id := sessionID + "#C" + value.String(seq)
			refs := normalizedArray(append(value.List(cp["artifacts"]), value.List(cp["nextActions"])...))
			risk := checkpointRisk(cp)
			node := value.Pick(m, "sessionId", "project", "agent")
			for k, v := range (R{"id": "checkpoint:" + id, "type": "checkpoint", "label": value.Concat("C", value.String(seq), " · ", value.String(value.Or(cp["status"], m["status"]))), "summary": value.Or(cp["summary"], "No checkpoint summary recorded."), "sourcePath": g.relative(filepath.Join(item.dir, "l1-checkpoints.jsonl")), "trust": checkpointTrust(cp), "risk": risk, "refs": refs, "metadata": R{"nextActions": value.Or(cp["nextActions"], []string{}), "telemetry": value.Or(cp["telemetry"], R{})}}) {
				node[k] = v
			}
			for _, k := range []string{"status", "ts"} {
				if v, ok := cp[k]; ok {
					node[k] = v
				}
			}
			g.addNode(node)
			g.edge(nodeID, "checkpoint:"+id, "contains", 0.92, "checkpoint")
			g.edge("checkpoint:"+id, nodeID, "summarizes", 0.62, "latest-state")
			g.refs("checkpoint:"+id, refs)
			if risk != "none" {
				g.edge("checkpoint:"+id, nodeID, "risk", 0.75, risk)
			}
		}
		if include {
			visible := events[max(0, len(events)-perSession):]
			for i, event := range visible {
				if event == nil {
					return nil, fmt.Errorf("Cannot read properties of null (reading 'seq')")
				}
				seq := normalizedPositive(event["seq"], max(1, len(events)-len(visible)+i+1))
				id := "event:" + sessionID + "#" + value.String(seq)
				refs := normalizedArray(event["refs"])
				risk := "none"
				if len(refs) == 0 {
					risk = "missing-evidence"
				}
				node := value.Pick(m, "sessionId", "project", "agent")
				for k, v := range (R{"id": id, "type": "event", "label": value.String(value.Or(event["role"], "event")) + "/" + value.String(value.Or(event["kind"], "message")) + " #" + value.String(seq), "summary": graphClip(value.Or(event["text"], ""), 180), "sourcePath": g.relative(filepath.Join(item.dir, "l2-events.jsonl")), "trust": 0.6, "risk": risk, "refs": refs, "hiddenRaw": true, "metadata": value.Pick(event, "role", "kind")}) {
					node[k] = v
				}
				value.Object(node["metadata"])["turn"] = value.Or(event["turn"], nil)
				if v, ok := event["ts"]; ok {
					node["ts"] = v
				}
				g.addNode(node)
				g.edge(nodeID, id, "contains", 0.55, "event")
				if cp := value.Last(checkpoints); cp != nil {
					latest := normalizedPositive(cp["seq"], len(checkpoints))
					g.edge("checkpoint:"+sessionID+"#C"+value.String(latest), id, "summarizes", 0.45, "event-window")
				}
				g.refs(id, refs)
				emitted++
			}
		}
		g.lineage(item.dir, m, nodeID)
	}
	nodeCap := limit * 32
	if include {
		nodeCap = limit * max(32, perSession+18)
	}
	nodes := value.Take(g.nodes, max(1, nodeCap))
	ids := map[string]bool{}
	for _, node := range nodes {
		ids[value.String(node["id"])] = true
	}
	edges := []R{}
	for _, edge := range g.edges {
		if ids[value.String(edge["source"])] && ids[value.String(edge["target"])] {
			edges = append(edges, edge)
		}
	}
	edges = value.Take(edges, max(1, nodeCap*2))
	risks := R{"none": 0, "stale": 0, "blocked": 0, "failed": 0, "missing-evidence": 0}
	summary := R{"nodes": len(nodes), "edges": len(edges), "sessions": 0, "checkpoints": 0, "events": emitted, "refs": 0, "hiddenEvents": hidden, "risks": risks}
	for _, node := range nodes {
		risk := value.String(node["risk"])
		risks[risk] = int(value.Number(risks[risk])) + 1
		switch node["type"] {
		case "session":
			summary["sessions"] = int(value.Number(summary["sessions"])) + 1
		case "checkpoint":
			summary["checkpoints"] = int(value.Number(summary["checkpoints"])) + 1
		case "ref":
			summary["refs"] = int(value.Number(summary["refs"])) + 1
		}
	}
	if l.Err() != nil {
		return nil, l.Err()
	}
	return R{"schemaVersion": 1, "generatedAt": s.Now().UTC().Format("2006-01-02T15:04:05.000Z"), "project": project, "root": root, "limits": R{"requestedLimit": limit, "includeEvents": include, "eventsPerSession": perSession}, "summary": summary, "nodes": nodes, "edges": edges, "warnings": g.warnings}, ctx.Err()
}
