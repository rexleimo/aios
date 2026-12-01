package rexprojection

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	files "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem/skills"
	skills "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/skills"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func requested(values []string) ([]string, error) {
	providers := registry.RuntimeClientProviders()
	all := []string{}
	for _, runtime := range registry.RuntimeIDs() {
		all = append(all, providers[runtime])
	}
	result := []string{}
	seen := map[string]bool{}
	for _, raw := range values {
		value := text16.RootLower(text16.TrimSpace(raw))
		if value == "" {
			value = "all"
		}
		expanded := []string{value}
		if value == "all" {
			expanded = all
		} else {
			known := false
			for _, id := range all {
				if id == value {
					known = true
					break
				}
			}
			if !known {
				return nil, fmt.Errorf("unsupported client: %s", value)
			}
		}
		for _, id := range expanded {
			if !seen[id] {
				result = append(result, id)
				seen[id] = true
			}
		}
	}
	return result, nil
}
func (s Service) target(ctx context.Context, client, scope string) (string, error) {
	if scope == "global" {
		home := s.Homes[client]
		if home == "" {
			return "", fmt.Errorf("canonical client home unavailable: %s", client)
		}
		return filepath.Join(home, "skills"), nil
	}
	// Reuse the canonical skill source manifest owner instead of maintaining
	// another per-client discovery-root table in this adapter.
	owner := skills.Service{Files: files.Store{}}
	manifest, err := owner.LoadManifest(ctx, s.InstallRoot)
	if err != nil {
		return "", err
	}
	value := manifest.Roots.Get(client)
	if value == nil {
		return "", fmt.Errorf("No generated target root configured for surface: %s", client)
	}
	relative := value.CoerceString()
	if relative == "" || filepath.IsAbs(relative) || strings.ContainsAny(relative, "\\:\x00") || strings.HasPrefix(relative, "../") || relative == ".." || filepath.ToSlash(filepath.Clean(relative)) != relative {
		return "", fmt.Errorf("invalid project skill root")
	}
	return filepath.Join(s.Workspace, filepath.FromSlash(relative)), nil
}
