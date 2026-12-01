package surface

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
	"strings"
)

func unrecognized(target, linkTarget string) bool {
	resolved := linkTarget
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(filepath.Dir(target), resolved)
	}
	if filepath.Base(resolved) != filepath.Base(target) || filepath.Base(filepath.Dir(resolved)) != "skills" {
		return false
	}
	for _, segment := range strings.Split(resolved, string(filepath.Separator)) {
		if strings.Contains(strings.ToLower(segment), "superpowers") {
			return true
		}
	}
	return false
}
func nativeSource(paths paths, h home, target, linkTarget string) string {
	if !filepath.IsAbs(linkTarget) || linkTarget != filepath.Clean(linkTarget) {
		return ""
	}
	name := filepath.Base(target)
	if linkTarget == filepath.Join(paths.source, "skills", name) {
		return linkTarget
	}
	if h.client != "claude" {
		return ""
	}
	plugin := filepath.Join(h.path, "plugins/cache/claude-plugins-official/superpowers")
	relative, err := filepath.Rel(plugin, linkTarget)
	parts := strings.Split(relative, string(filepath.Separator))
	if err == nil && !strings.HasPrefix(relative, "..") && !filepath.IsAbs(relative) && len(parts) == 3 && parts[0] != "" && parts[1] == "skills" && parts[2] == name {
		return linkTarget
	}
	return ""
}
func knownSource(paths paths, h home, name string) bool {
	if inspectSource(filepath.Join(paths.source, "skills", name), true) == "directory" {
		return true
	}
	if h.client != "claude" {
		return false
	}
	plugin := filepath.Join(h.path, "plugins/cache/claude-plugins-official/superpowers")
	versions, _ := os.ReadDir(plugin)
	for _, version := range versions {
		if version.IsDir() && inspectSource(filepath.Join(plugin, version.Name(), "skills", name), true) == "directory" {
			return true
		}
	}
	return false
}
func discover(paths paths, shared bool) ([]projection, []j.Value) {
	projections := []projection{}
	conflicts := []j.Value{}
	homes := paths.homes
	if shared {
		homes = []home{{"agents", paths.agents}}
	}
	for _, h := range homes {
		skillRoot := filepath.Join(h.path, "skills")
		items, err := os.ReadDir(skillRoot)
		if err != nil {
			reason := "native-skills-inspection-failed"
			target := skillRoot
			if shared {
				reason = "shared-agent-skills-inspection-failed"
				if os.IsNotExist(err) {
					info, e := os.Stat(h.path)
					if e != nil || info.IsDir() {
						continue
					}
					target = h.path
					reason = "shared-agent-home-inspection-failed"
				}
			} else if os.IsNotExist(err) {
				continue
			}
			conflicts = append(conflicts, p.Object("path", target, "reason", reason))
			continue
		}
		for _, item := range items {
			target := filepath.Join(skillRoot, item.Name())
			source := filepath.Join(paths.source, "skills", item.Name())
			if item.Type()&os.ModeSymlink == 0 {
				known := inspectSource(source, true) == "directory"
				if !shared {
					known = knownSource(paths, h, item.Name())
				}
				if item.IsDir() && known {
					conflicts = append(conflicts, p.Object("path", target, "reason", "projection-is-not-a-symlink"))
				}
				continue
			}
			current := inspectLink(target)
			if current.kind == "error" {
				conflicts = append(conflicts, p.Object("path", target, "reason", "projection-inspection-failed"))
				continue
			}
			if current.kind != "link" {
				continue
			}
			expected := ""
			if shared {
				if filepath.IsAbs(current.target) && current.target == filepath.Clean(current.target) && current.target == source {
					expected = source
				}
			} else {
				expected = nativeSource(paths, h, target, current.target)
			}
			if expected != "" {
				projections = append(projections, projection{target, expected, true})
			} else if unrecognized(target, current.target) {
				conflicts = append(conflicts, p.Object("path", target, "reason", "unrecognized-superpowers-skill-link"))
			}
		}
	}
	return projections, conflicts
}
func consumers(paths paths, managed map[string]bool) []j.Value {
	roots := []string{filepath.Join(paths.agents, "skills")}
	for _, h := range paths.homes {
		roots = append(roots, filepath.Join(h.path, "skills"))
	}
	seen := map[string]bool{}
	conflicts := []j.Value{}
	for _, root := range roots {
		if seen[root] {
			continue
		}
		seen[root] = true
		items, err := os.ReadDir(root)
		if err != nil {
			if !os.IsNotExist(err) {
				conflicts = append(conflicts, p.Object("path", root, "reason", "legacy-source-consumer-inspection-failed"))
			}
			continue
		}
		for _, item := range items {
			if item.Type()&os.ModeSymlink == 0 {
				continue
			}
			target := filepath.Join(root, item.Name())
			if managed[target] {
				continue
			}
			raw, err := os.Readlink(target)
			if err != nil {
				conflicts = append(conflicts, p.Object("path", target, "reason", "legacy-source-consumer-inspection-failed"))
				continue
			}
			if !filepath.IsAbs(raw) {
				raw = filepath.Join(root, raw)
			}
			if inside(paths.source, raw) {
				conflicts = append(conflicts, p.Object("path", target, "reason", "legacy-source-has-unrecognized-consumer"))
			}
		}
	}
	return conflicts
}
