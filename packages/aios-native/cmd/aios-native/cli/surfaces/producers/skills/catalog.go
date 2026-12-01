// Package skills installs the canonical catalog through the existing skill tree owner.
package skills

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	files "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem/skills"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	app "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/skills"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type entry struct {
	name, relative, source, generated string
	clients, scopes                   []string
	targets                           map[string]string
}
type catalog struct {
	entries []entry
	roots   map[string]string
}

var aliases = map[string]string{"aios-long-running-harness": "aios-harness"}

func list(value *v.Value) []string {
	result := []string{}
	if value != nil && value.Kind == v.Array {
		for _, item := range value.Items {
			if text := text16.TrimSpace(item.CoerceString()); text != "" && !has(result, text) {
				result = append(result, text)
			}
		}
	}
	return result
}
func has(items []string, item string) bool {
	for _, v := range items {
		if v == item {
			return true
		}
	}
	return false
}
func relativePath(raw string) bool {
	return raw != "" && raw != "." && raw != ".." && !filepath.IsAbs(raw) && !strings.ContainsAny(raw, "\\:\x00") && !strings.HasPrefix(raw, "../") && filepath.ToSlash(filepath.Clean(raw)) == raw
}
func load(ctx context.Context, root string) (catalog, error) {
	result := catalog{roots: map[string]string{}}
	store := files.Store{}
	service := app.Service{Files: store}
	manifest, err := service.LoadManifest(ctx, root)
	if err != nil {
		return result, err
	}
	raw, err := store.Read(ctx, filepath.Join(root, "config", "skills-sync-manifest.json"))
	if err != nil {
		return result, err
	}
	parsed, err := v.Parse(raw)
	if err != nil {
		return result, err
	}
	for _, key := range manifest.Roots.Keys() {
		value := manifest.Roots.Get(key).CoerceString()
		if !relativePath(value) {
			return result, fmt.Errorf("invalid generated skill root: %s", value)
		}
		result.roots[key] = value
	}
	rows := parsed.Get("skills")
	byRelative := map[string]*v.Value{}
	if rows != nil && rows.Kind == v.Array {
		for _, row := range rows.Items {
			byRelative[row.Get("relativeSkillPath").CoerceString()] = row
		}
	}
	for _, skill := range manifest.Skills {
		if !relativePath(skill.RelativeSkillPath) {
			return result, fmt.Errorf("invalid canonical skill path: %s", skill.RelativeSkillPath)
		}
		source := filepath.Join(root, "skill-sources", skill.RelativeSkillPath)
		row := byRelative[skill.RelativeSkillPath]
		if row == nil {
			raw, err := os.ReadFile(filepath.Join(source, "SKILL.md"))
			if err != nil {
				return result, err
			}
			row = app.ParseFrontmatter(text16.DecodeUTF8(raw))
			if row.Get("installCatalogName") == nil {
				row.Set("installCatalogName", row.Get("name"))
			}
		}
		name := row.Get("installCatalogName")
		if name == nil || name.Kind == v.Null {
			continue
		}
		nameText := text16.TrimSpace(name.CoerceString())
		if nameText == "" {
			continue
		}
		if !relativePath(nameText) || strings.Contains(nameText, "/") {
			return result, fmt.Errorf("invalid catalog skill name: %s", nameText)
		}
		result.entries = append(result.entries, entry{name: nameText, relative: skill.RelativeSkillPath, source: source, clients: list(row.Get("clients")), scopes: list(row.Get("scopes")), targets: skill.TargetRelativePathBySurface})
	}
	sort.SliceStable(result.entries, func(i, j int) bool {
		if result.entries[i].name != result.entries[j].name {
			return result.entries[i].name < result.entries[j].name
		}
		return result.entries[i].source < result.entries[j].source
	})
	return result, nil
}

func (c catalog) selectEntries(client, scope string, selected []string) ([]entry, error) {
	normalized := []string{}
	for _, item := range selected {
		item = text16.TrimSpace(item)
		if alias := aliases[item]; alias != "" {
			item = alias
		}
		if item != "" && !has(normalized, item) {
			normalized = append(normalized, item)
		}
	}
	selected = normalized
	result := []entry{}
	seen := map[string]string{}
	for _, e := range c.entries {
		if !has(e.clients, client) || !has(e.scopes, scope) || len(selected) > 0 && !has(selected, e.name) {
			continue
		}
		if source, found := seen[e.name]; found {
			if source != e.source {
				return nil, fmt.Errorf("Ambiguous skills for %s scope=%s: %s (%s, %s)", client, scope, e.name, source, e.source)
			}
			continue
		}
		seen[e.name] = e.source
		result = append(result, e)
	}
	return result, nil
}

func (e entry) linkSources(c catalog, root, client string) (source, generated string, err error) {
	relative := e.targets[client]
	if relative == "" {
		relative = e.relative
	}
	if !relativePath(relative) {
		return "", "", fmt.Errorf("invalid generated skill path")
	}
	generated = filepath.Join(root, c.roots[client], relative)
	source = e.source
	if _, overlayErr := os.Stat(filepath.Join(e.source, "clients", client)); overlayErr == nil || relative != e.relative {
		source = generated
	}
	return source, generated, nil
}
