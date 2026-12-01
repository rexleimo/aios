package projections

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

const agentBegin = "<!-- AIOS-GENERATED: orchestrator-agents v1 -->"
const agentEnd = "<!-- END AIOS-GENERATED -->"
const routeBegin = "<!-- AIOS ROUTE COMMAND BEGIN -->"
const routeEnd = "<!-- AIOS ROUTE COMMAND END -->"

// CanonicalAgentManaged checks both file identity and the complete managed
// envelope. A marker inside user text is not ownership of that file.
func CanonicalAgentManaged(text, id, file string) bool {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	nonempty := func(rows []string) []string {
		out := []string{}
		for _, line := range rows {
			if strings.TrimSpace(line) != "" {
				out = append(out, line)
			}
		}
		return out
	}
	if strings.EqualFold(filepath.Ext(file), ".toml") {
		rows := nonempty(lines)
		if len(rows) == 0 || rows[0] != "# "+agentBegin || rows[len(rows)-1] != "# "+agentEnd {
			return false
		}
		for _, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "name = ") {
				match := regexp.MustCompile(`^name\s*=\s*"([^"]+)"\s*$`).FindStringSubmatch(strings.TrimSpace(line))
				return len(match) > 1 && match[1] == id
			}
		}
		return false
	}
	if !strings.HasPrefix(text, "---\n") {
		return false
	}
	close := strings.Index(text[4:], "\n---\n")
	if close < 0 {
		return false
	}
	name := false
	for _, line := range strings.Split(text[4:4+close], "\n") {
		if strings.HasPrefix(line, "name: ") {
			name = line == "name: "+id
			break
		}
	}
	body := nonempty(strings.Split(text[4+close+5:], "\n"))
	return name && len(body) > 0 && body[0] == agentBegin && body[len(body)-1] == agentEnd
}

func renderCanonical(previous string, exists bool, operation Operation, uninstall bool) (Rendered, bool, error) {
	result := Rendered{Text: previous, Status: "reused"}
	kind := operation.Kind
	if !strings.HasPrefix(kind, "canonical-") {
		return result, false, nil
	}
	if operation.Content == nil || operation.Content.Kind != v.String {
		return result, true, fmt.Errorf("canonical operation requires exact text: %s", kind)
	}
	next := operation.Content.Text
	id := strings.TrimSuffix(filepath.Base(operation.TargetPath), filepath.Ext(operation.TargetPath))
	switch kind {
	case "canonical-agent-file", "canonical-agent-remove":
		if kind == "canonical-agent-file" && !CanonicalAgentManaged(next, id, operation.TargetPath) {
			return result, true, fmt.Errorf("malformed canonical agent content: %s", operation.TargetPath)
		}
		if exists && previous != "" && !CanonicalAgentManaged(previous, id, operation.TargetPath) {
			if strings.Contains(previous, agentBegin) || strings.Contains(previous, agentEnd) {
				return result, true, fmt.Errorf("malformed managed file: %s", operation.TargetPath)
			}
			if uninstall || kind == "canonical-agent-remove" {
				result.Status = "skipped"
				return result, true, nil
			}
			return result, true, fmt.Errorf("unmanaged conflict: %s", operation.TargetPath)
		}
		if kind == "canonical-agent-remove" || uninstall {
			if !exists || previous == "" {
				return result, true, nil
			}
			if kind == "canonical-agent-remove" && previous != next {
				return result, true, fmt.Errorf("canonical agent changed since planning: %s", operation.TargetPath)
			}
			result.Text = ""
			result.Remove = true
			result.Status = "removed"
			return result, true, nil
		}
	case "canonical-route-file":
		managed := strings.Contains(previous, routeBegin) && strings.Contains(previous, routeEnd)
		if !strings.Contains(next, routeBegin) || !strings.Contains(next, routeEnd) {
			return result, true, fmt.Errorf("malformed canonical route content: %s", operation.TargetPath)
		}
		if uninstall {
			if previous == "" {
				return result, true, nil
			}
			if !managed {
				result.Status = "skipped"
				return result, true, nil
			}
			result.Text = ""
			result.Remove = true
			result.Status = "removed"
			return result, true, nil
		}
		if previous == next {
			return result, true, nil
		}
		if previous != "" && !managed {
			result.Status = "skipped"
			return result, true, nil
		}
	case "canonical-agent-compatibility":
		parsed, err := v.Parse([]byte(next))
		if err != nil || parsed.Kind != v.Object || parsed.Get("schemaVersion") == nil || parsed.Get("schemaVersion").Numeric != 1 || parsed.Get("agents") == nil || parsed.Get("agents").Kind != v.Object {
			return result, true, fmt.Errorf("invalid canonical agent compatibility export")
		}
	default:
		return result, true, fmt.Errorf("unsupported native operation: %s", kind)
	}
	if previous == next {
		return result, true, nil
	}
	result.Text = next
	result.Status = "installed"
	if exists {
		result.Status = "updated"
	}
	return result, true, nil
}
