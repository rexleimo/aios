package skills

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Skill struct {
	RelativeSkillPath           string
	RepoTargets                 []string
	TargetRelativePathBySurface map[string]string
}
type Manifest struct {
	Roots                              *v.Value
	Skills                             []Skill
	LegacyUnmanaged, LegacyReplaceable []string
}

func normalized(value *v.Value) string {
	if !value.Truthy() {
		return ""
	}
	return text16.TrimSpace(value.CoerceString())
}
func stringList(value *v.Value) []string {
	result := []string{}
	seen := map[string]bool{}
	if value != nil && value.Kind == v.Array {
		for _, item := range value.Items {
			if text := normalized(item); text != "" && !seen[text] {
				seen[text] = true
				result = append(result, text)
			}
		}
	}
	return result
}
func skillEntry(value *v.Value) Skill {
	entry := Skill{RelativeSkillPath: normalized(value.Get("relativeSkillPath")), RepoTargets: stringList(value.Get("repoTargets")), TargetRelativePathBySurface: map[string]string{}}
	for _, key := range value.Get("targetRelativePathBySurface").Keys() {
		if text := normalized(value.Get("targetRelativePathBySurface").Get(key)); text != "" {
			entry.TargetRelativePathBySurface[text16.TrimSpace(key)] = text
		}
	}
	return entry
}
func (s *Service) LoadManifest(ctx context.Context, root string) (Manifest, error) {
	file := filepath.Join(root, "config", "skills-sync-manifest.json")
	if !s.Files.Exists(file) {
		return Manifest{}, fmt.Errorf("Skills sync manifest not found: %s", file)
	}
	raw, err := s.Files.Read(ctx, file)
	if err != nil {
		return Manifest{}, err
	}
	parsed, err := v.Parse(raw)
	if err != nil {
		return Manifest{}, err
	}
	manifest := Manifest{Roots: v.NewObject(), Skills: []Skill{}, LegacyUnmanaged: stringList(parsed.Get("legacyUnmanaged")), LegacyReplaceable: stringList(parsed.Get("legacyReplaceable"))}
	for _, key := range parsed.Get("generatedRoots").Keys() {
		if value := normalized(parsed.Get("generatedRoots").Get(key)); value != "" {
			manifest.Roots.Set(text16.TrimSpace(key), v.NewString(value))
		}
	}
	if rows := parsed.Get("skills"); rows != nil && rows.Kind == v.Array && len(rows.Items) > 0 {
		for _, row := range rows.Items {
			if entry := skillEntry(row); entry.RelativeSkillPath != "" {
				manifest.Skills = append(manifest.Skills, entry)
			}
		}
		return manifest, nil
	}
	directory := filepath.Join(root, "skill-sources")
	scan := func(folder, prefix string, hidden bool) error {
		if !s.Files.Exists(folder) {
			return nil
		}
		entries, err := s.Files.List(ctx, folder)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.Directory || !hidden && strings.HasPrefix(entry.Name, ".") {
				continue
			}
			skillPath := filepath.Join(folder, entry.Name, "SKILL.md")
			if !s.Files.Exists(skillPath) {
				continue
			}
			raw, err := s.Files.Read(ctx, skillPath)
			if err != nil {
				return err
			}
			front := ParseFrontmatter(text16.DecodeUTF8(raw))
			if !front.Get("name").Truthy() {
				continue
			}
			relative := entry.Name
			if prefix != "" {
				relative = prefix + "/" + relative
			}
			front.Set("relativeSkillPath", v.NewString(relative))
			manifest.Skills = append(manifest.Skills, skillEntry(front))
		}
		return nil
	}
	if err := scan(directory, "", false); err != nil {
		return Manifest{}, err
	}
	if err := scan(filepath.Join(directory, ".system"), ".system", true); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}
func ownedSurfaces(roots *v.Value, selected []string) []string {
	if len(selected) == 0 {
		selected = roots.Keys()
	}
	owners := map[string]string{}
	for _, surface := range roots.Keys() {
		root := normalized(roots.Get(surface))
		if _, seen := owners[root]; root != "" && !seen {
			owners[root] = surface
		}
	}
	seen := map[string]bool{}
	result := []string{}
	for _, surface := range selected {
		root := normalized(roots.Get(surface))
		if root == "" || seen[root] {
			continue
		}
		seen[root] = true
		if owners[root] == surface {
			result = append(result, surface)
		}
	}
	return result
}
