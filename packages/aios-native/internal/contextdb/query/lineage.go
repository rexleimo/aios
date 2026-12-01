package query

import (
	"os"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func exists(file string) bool { _, err := os.Stat(file); return err == nil }
func (g *graph) workspaceMemory(dbRoot, project, root string) {
	file := filepath.Join(dbRoot, ".workspace-memory.json")
	pinned := filepath.Join(dbRoot, "sessions", "workspace-memory--default", "pinned.md")
	if !exists(file) && !exists(pinned) {
		return
	}
	summary := value.Units("")
	if exists(pinned) {
		raw, _ := os.ReadFile(pinned)
		summary = graphClip(text16.DecodeUTF8(raw), 220)
	}
	memory := g.readValue(file)
	if memory == nil {
		memory = R{}
	}
	source := file
	if exists(pinned) {
		source = pinned
	}
	var text any = "Durable workspace memory and pinned facts."
	if len(summary) > 0 {
		text = summary
	}
	g.addNode(R{"id": "workspace-memory:default", "type": "workspace-memory", "label": "Workspace memory", "summary": text, "project": project, "sourcePath": g.relative(source), "trust": 0.85, "risk": "none", "refs": []string{}, "metadata": memory})
	g.edge(root, "workspace-memory:default", "contains", 0.86, "workspace-memory")
}
func (g *graph) lineage(dir string, meta R, session string) {
	for _, kind := range []string{"continuity", "handoff"} {
		file := filepath.Join(dir, kind+".json")
		metadata := g.readValue(file)
		if !value.Truth(metadata) {
			continue
		}
		raw := value.Object(metadata)
		refs := append(normalizedArray(raw["touchedFiles"]), normalizedArray(raw["nextActions"])...)
		if kind == "handoff" {
			refs = append(refs, normalizedArray(raw["blockers"])...)
		}
		refs = value.Unique(refs)
		id := kind + ":" + value.String(meta["sessionId"])
		node := R{"id": id, "type": kind, "label": "Continuity summary", "summary": value.Or(raw["summary"], value.Or(raw["intent"], "Continuity state for session handoff.")), "sessionId": meta["sessionId"], "project": meta["project"], "agent": meta["agent"], "sourcePath": g.relative(file), "ts": value.String(value.Or(raw["updatedAt"], value.Or(meta["updatedAt"], ""))), "trust": 0.78, "risk": "none", "refs": refs, "metadata": metadata}
		strength, inherit := 0.78, 0.68
		if kind == "handoff" {
			delete(node, "ts")
			node["label"] = "Handoff"
			node["summary"] = value.String(value.Or(raw["progress"], value.Or(raw["intent"], "Explicit handoff packet.")))
			node["trust"] = 0.74
			if len(refs) == 0 {
				node["risk"] = "missing-evidence"
			}
			strength, inherit = 0.72, 0.7
		}
		g.addNode(node)
		g.edge(session, id, "contains", strength, kind)
		g.edge(id, session, "inherits", inherit, kind)
		g.refs(id, refs)
	}
}
