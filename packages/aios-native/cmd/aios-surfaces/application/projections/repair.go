package projections

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

type RepairTarget struct {
	Path    string `json:"path"`
	Existed bool   `json:"existed"`
	Type    string `json:"type"`
}
type RepairManifest struct {
	Kind    string         `json:"kind"`
	DryRun  bool           `json:"dryRun"`
	Targets []RepairTarget `json:"targets"`
}
type RepairResult struct {
	Restored, Removed int
	Entries           []string
}

// Repair rollback is intentionally separate from staged installation, MCP
// compensation and Execution snapshots. Preflight prevents deleting a current
// target when the manifest's required recovery bytes are missing.
func RollbackNativeRepair(ctx context.Context, files d.Files, root, id string, manifest RepairManifest, dryRun bool) (RepairResult, error) {
	result := RepairResult{Entries: []string{}}
	if manifest.Kind != "native-repair" {
		return result, fmt.Errorf("not a native repair manifest")
	}
	if manifest.DryRun {
		return result, fmt.Errorf("[repair] %s was dry-run only and has no rollback snapshot", id)
	}
	if id == "" || strings.ContainsAny(id, "/\\:") || id == ".." {
		return result, fmt.Errorf("invalid repair id")
	}
	paths := []string{}
	for _, target := range manifest.Targets {
		relative := filepath.Clean(target.Path)
		if relative == "." || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return result, fmt.Errorf("invalid repair target")
		}
		paths = append(paths, relative)
		if target.Existed && !dryRun {
			backup := filepath.Join(root, ".aios", "repairs", id, "backup", relative)
			inventory, err := files.Inventory(ctx, backup)
			if err != nil {
				return result, err
			}
			if len(inventory) == 0 {
				return result, fmt.Errorf("missing native repair backup: %s", relative)
			}
		}
	}
	for i, target := range manifest.Targets {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		relative := paths[i]
		destination := filepath.Join(root, relative)
		if !dryRun {
			if err := files.Remove(ctx, destination); err != nil {
				return result, err
			}
			if target.Existed {
				if err := files.Copy(ctx, filepath.Join(root, ".aios", "repairs", id, "backup", relative), destination); err != nil {
					return result, err
				}
			}
		}
		if target.Existed {
			result.Restored++
		} else {
			result.Removed++
		}
		result.Entries = append(result.Entries, relative)
	}
	return result, nil
}
