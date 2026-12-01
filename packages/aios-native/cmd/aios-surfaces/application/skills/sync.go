package skills

import (
	"context"
	"path/filepath"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func (s *Service) Sync(ctx context.Context, root string) (result *v.Value, err error) {
	release, err := s.Files.Acquire(ctx, root)
	if err != nil {
		return nil, err
	}
	defer func() {
		if releaseErr := release(); releaseErr != nil {
			err = releaseErr
		}
	}()
	manifest, err := s.LoadManifest(ctx, root)
	if err != nil {
		return nil, err
	}
	results := v.NewArray()
	surfaces := ownedSurfaces(manifest.Roots, nil)
	for _, surface := range surfaces {
		targetRoot := manifest.Roots.Get(surface).Text
		rootAbs := filepath.Join(root, targetRoot)
		expected := map[string]bool{}
		counts := map[string]int{"installed": 0, "updated": 0, "reused": 0, "skipped": 0, "removed": 0}
		for _, entry := range manifest.Skills {
			selected := false
			for _, name := range entry.RepoTargets {
				selected = selected || name == surface
			}
			if !selected {
				continue
			}
			relative := entry.RelativeSkillPath
			if mapped := entry.TargetRelativePathBySurface[surface]; mapped != "" {
				relative = mapped
			}
			target := filepath.Join(rootAbs, relative)
			expected[target] = true
			materialized, err := s.materialize(ctx, root, entry, surface, relative)
			if err != nil {
				return nil, err
			}
			if !s.Files.Exists(target) {
				if err = s.Files.ReplaceTree(ctx, target, materialized); err != nil {
					return nil, err
				}
				counts["installed"]++
				continue
			}
			current, err := s.Files.ReadTree(ctx, target)
			if err != nil {
				return nil, err
			}
			meta, err := readMetadata(current)
			if err != nil {
				return nil, err
			}
			wanted := metadata(entry, surface, relative)
			if matches(meta, wanted, false) {
				if snapshotEqual(current, materialized, false) {
					counts["reused"]++
					continue
				}
				if err = s.Files.ReplaceTree(ctx, target, materialized); err != nil {
					return nil, err
				}
				counts["updated"]++
				continue
			}
			if matches(meta, wanted, true) {
				if err = s.Files.ReplaceTree(ctx, target, materialized); err != nil {
					return nil, err
				}
				s.log("[skills] migrated legacy managed target: %s", formatPath(root, target))
				counts["updated"]++
				continue
			}
			if snapshotEqual(current, materialized, false) || snapshotEqual(current, materialized, true) {
				if err = s.Files.Write(ctx, filepath.Join(target, MetadataFile), materialized[MetadataFile].Raw); err != nil {
					return nil, err
				}
				counts["updated"]++
				continue
			}
			replaceable := false
			for _, name := range manifest.LegacyReplaceable {
				replaceable = replaceable || filepath.Clean(filepath.Join(root, name)) == filepath.Clean(target)
			}
			if replaceable {
				if err = s.Files.ReplaceTree(ctx, target, materialized); err != nil {
					return nil, err
				}
				s.log("[skills] replaced legacy target: %s", formatPath(root, target))
				counts["updated"]++
				continue
			}
			unmanaged := false
			for _, name := range manifest.LegacyUnmanaged {
				unmanaged = unmanaged || filepath.Clean(filepath.Join(root, name)) == filepath.Clean(target)
			}
			if !unmanaged {
				s.log("[skills] skip unmanaged blocker: %s%s", formatPath(root, target), describeDiff(current, materialized))
			}
			counts["skipped"]++
		}
		targets, err := s.managedTargets(ctx, rootAbs)
		if err != nil {
			return nil, err
		}
		for _, target := range targets {
			if expected[target] || !s.Files.Exists(target) {
				continue
			}
			raw, err := s.Files.Read(ctx, filepath.Join(target, MetadataFile))
			if err != nil {
				return nil, err
			}
			meta, err := v.Parse(raw)
			if err != nil {
				return nil, err
			}
			relative, err := filepath.Rel(rootAbs, target)
			if err != nil {
				return nil, err
			}
			wanted := v.NewObject(v.Field("targetSurface", v.NewString(surface)), v.Field("targetRelativePath", v.NewString(filepath.ToSlash(relative))), v.Field("relativeSkillPath", meta.Get("relativeSkillPath").Clone()), v.Field("source", meta.Get("source").Clone()))
			misprojected := validSource(meta) && matches(meta, wanted, true)
			orphan := identity(meta) && validSource(meta) && !s.Files.Exists(filepath.Join(root, meta.Get("source").Text))
			if !misprojected && !orphan {
				continue
			}
			if err = s.Files.RemoveTree(ctx, target); err != nil {
				return nil, err
			}
			counts["removed"]++
			if misprojected {
				s.log("[skills] removed misprojected legacy managed target: %s", formatPath(root, target))
			} else {
				s.log("[skills] removed orphaned managed target (source skill deleted): %s", formatPath(root, target))
			}
		}
		row := v.NewObject(v.Field("surface", v.NewString(surface)), v.Field("targetRoot", v.NewString(targetRoot)))
		for _, key := range []string{"installed", "updated", "reused", "skipped", "removed"} {
			row.Set(key, v.NewNumber(float64(counts[key])))
		}
		results.Items = append(results.Items, row)
	}
	return v.NewObject(v.Field("ok", v.NewBool(true)), v.Field("results", results)), nil
}
func formatPath(root, target string) string {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return target
	}
	if relative == "" {
		return "."
	}
	return relative
}
func (s *Service) managedTargets(ctx context.Context, root string) ([]string, error) {
	result := []string{}
	if !s.Files.Exists(root) {
		return result, nil
	}
	entries, err := s.Files.List(ctx, root)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.Directory {
			continue
		}
		folder := filepath.Join(root, entry.Name)
		if s.Files.Exists(filepath.Join(folder, MetadataFile)) {
			result = append(result, folder)
		}
		nested, err := s.managedTargets(ctx, folder)
		if err != nil {
			return nil, err
		}
		result = append(result, nested...)
	}
	return result, nil
}
