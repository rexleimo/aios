package yaml

import "strings"

// The parser keeps comment text; document presentation additionally records
// separation before/after comments. Preserve that information from raw input.
func (d *document) presentation(text string) string {
	type gap struct{ before, after bool }
	gaps := map[string]gap{}
	lines := strings.Split(strings.ReplaceAll(d.raw, "\r\n", "\n"), "\n")
	for i, line := range lines {
		key := strings.TrimSpace(line)
		if !strings.HasPrefix(key, "#") {
			continue
		}
		g := gaps[key]
		g.before = g.before || i > 0 && strings.TrimSpace(lines[i-1]) == ""
		g.after = g.after || i+1 < len(lines)-1 && strings.TrimSpace(lines[i+1]) == ""
		gaps[key] = g
	}
	out := []string{}
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		g := gaps[strings.TrimSpace(line)]
		if g.before && len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, "")
		}
		out = append(out, line)
		if g.after {
			out = append(out, "")
		}
	}
	// Document trailing comments are separated from content by the source API.
	last := len(out) - 1
	for last >= 0 && strings.HasPrefix(strings.TrimSpace(out[last]), "#") {
		last--
	}
	if last >= 0 && last < len(out)-1 && out[last] != "" {
		out = append(out[:last+1], append([]string{""}, out[last+1:]...)...)
	}
	return strings.Join(out, "\n") + "\n"
}
