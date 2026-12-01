package query

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type graph struct {
	workspace    string
	l            *value.Language
	nodes, edges []R
	ids          map[string]bool
	warnings     []string
}

var secretPattern = regexp.MustCompile(`(?i)\b((?:api[_-]?key|token|secret|password|authorization))\s*[:=]\s*["']?[^"'\s]+`)
var bearerPattern = regexp.MustCompile(`\bBearer\s+[A-Za-z0-9._~+/-]+=*`)
var unsafeID = regexp.MustCompile(`[^a-z0-9._-]+`)

func replaceText(text value.Text, pattern *regexp.Regexp, replace func(string) string) value.Text {
	decoded := text.String()
	out := value.Text{}
	previous := 0
	for _, match := range pattern.FindAllStringIndex(decoded, -1) {
		start, end := len(value.Units(decoded[:match[0]])), len(value.Units(decoded[:match[1]]))
		out = value.Concat(out, text.Slice(previous, start), replace(decoded[match[0]:match[1]]))
		previous = end
	}
	return value.Concat(out, text.Slice(previous, len(text)))
}
func graphClip(raw any, n int) value.Text {
	t := value.Inline(raw)
	t = replaceText(t, secretPattern, func(s string) string { m := secretPattern.FindStringSubmatch(s); return m[1] + "=[redacted]" })
	t = replaceText(t, bearerPattern, func(string) string { return "Bearer [redacted]" })
	if len(t) > n {
		return value.Concat(t.Slice(0, max(1, n)).TrimEnd(), "…")
	}
	return t
}
func normalizedArray(v any) []string {
	out := []string{}
	for _, item := range value.List(v) {
		s := ""
		if !value.Nullish(item) {
			s = value.TrimString(value.String(item))
		}
		if s != "" {
			out = append(out, s)
		}
	}
	return value.Unique(out)
}
func normalizedPositive(v any, fallback int) float64 {
	n := value.Number(v)
	if !value.Finite(n) || n <= 0 {
		return float64(fallback)
	}
	return math.Floor(n)
}
func graphLimit(v any, fallback int) int {
	n := value.Number(v)
	if !value.Finite(n) || n <= 0 {
		return fallback
	}
	return max(1, int(math.Floor(math.Min(n, 500))))
}
func (g *graph) relative(file string) string {
	rel, err := filepath.Rel(g.workspace, file)
	if err == nil && rel != "" && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(file)
}
func (g *graph) addNode(node R) {
	id := value.String(node["id"])
	if g.ids[id] {
		return
	}
	g.ids[id] = true
	node = value.Clone(node)
	node["label"] = graphClip(node["label"], 80).String()
	node["summary"] = graphClip(node["summary"], 260).String()
	node["refs"] = value.Take(normalizedArray(node["refs"]), 12)
	trust := value.Number(node["trust"])
	if !value.Finite(trust) {
		trust = 0.5
	}
	node["trust"] = max(0, min(1, trust))
	g.nodes = append(g.nodes, node)
}
func (g *graph) edge(source, target, kind string, strength float64, label string) {
	if source == "" || target == "" || source == target {
		return
	}
	for _, edge := range g.edges {
		if edge["source"] == source && edge["target"] == target && edge["type"] == kind {
			return
		}
	}
	row := R{"source": source, "target": target, "type": kind, "strength": max(0, min(1, strength))}
	if label != "" {
		row["label"] = label
	}
	g.edges = append(g.edges, row)
}
func (g *graph) read(file string) R { return value.Object(g.readValue(file)) }
func (g *graph) readValue(file string) any {
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		g.warnings = append(g.warnings, fmt.Sprintf("Could not read %s: %s", file, err))
		return nil
	}
	raw = []byte(text16.DecodeUTF8(raw))
	if value.TrimString(string(raw)) == "" {
		return nil
	}
	var row any
	if err = text16.Unmarshal(raw, &row); err != nil {
		g.warnings = append(g.warnings, fmt.Sprintf("Could not read %s: %s", file, value.JSONError(raw, err)))
		return nil
	}
	return row
}
func (g *graph) lines(file string) []R {
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return []R{}
	}
	if err != nil {
		g.warnings = append(g.warnings, fmt.Sprintf("Could not read %s: %s", file, err))
		return []R{}
	}
	rows := []R{}
	for _, line := range strings.Split(text16.DecodeUTF8(raw), "\n") {
		if value.TrimString(line) == "" {
			continue
		}
		var rawRow any
		if text16.Unmarshal([]byte(line), &rawRow) != nil {
			g.warnings = append(g.warnings, "Skipped malformed JSONL row in "+file)
			continue
		}
		if rawRow == nil {
			rows = append(rows, nil)
		} else if row := value.Object(rawRow); row != nil {
			rows = append(rows, row)
		} else {
			rows = append(rows, R{})
		}
	}
	return rows
}
func (g *graph) refs(source string, refs []string) {
	for _, ref := range value.Take(normalizedArray(refs), 8) {
		base := filepath.Base(ref)
		if base == "" {
			base = ref
		}
		part := strings.Trim(unsafeID.ReplaceAllString(g.l.Lower(base), "-"), "-")
		part = value.Units(part).Slice(0, 80).String()
		if part == "" {
			part = "ref"
		}
		hash := sha256.Sum256([]byte(text16.UTF8(ref)))
		id := "ref:" + part + ":" + hex.EncodeToString(hash[:])[:10]
		path := ref
		if !filepath.IsAbs(path) {
			path = filepath.Join(g.workspace, path)
		}
		_, err := os.Stat(path)
		g.addNode(R{"id": id, "type": "ref", "label": base, "summary": ref, "sourcePath": ref, "trust": 0.7, "risk": "none", "refs": []string{ref}, "metadata": R{"exists": err == nil}})
		g.edge(source, id, "references", 0.72, "ref")
	}
}
func statusTrust(status any) float64 {
	if status == "done" {
		return 0.9
	}
	if status == "blocked" {
		return 0.35
	}
	return 0.65
}
func statusRisk(status any) string {
	if status == "blocked" {
		return "blocked"
	}
	return "none"
}
func checkpointTrust(cp R) float64 {
	t := value.Object(cp["telemetry"])
	v := value.Object(t["verification"])["result"]
	switch v {
	case "passed":
		return 0.95
	case "failed":
		return 0.25
	case "partial":
		return 0.65
	}
	if value.Truth(t["failureCategory"]) {
		return 0.35
	}
	return statusTrust(cp["status"])
}
func checkpointRisk(cp R) string {
	t := value.Object(cp["telemetry"])
	if value.Object(t["verification"])["result"] == "failed" || value.Truth(t["failureCategory"]) {
		return "failed"
	}
	return statusRisk(cp["status"])
}
