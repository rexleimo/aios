// Package standards hosts the independent Rex standards command without owning
// its rules, configuration interpretation or requested repository writes.
package standards

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
)

type Config struct {
	WorkspaceRoot string
	Output        io.Writer
	Error         io.Writer
}

var executablePath = os.Executable

func Run(ctx context.Context, args []string, config Config) error {
	installation := os.Getenv("AIOS_ROOT_DIR")
	if installation == "" {
		executable, err := executablePath()
		if err != nil {
			return err
		}
		installation = resolveInstallationRoot(executable)
	}
	return rex.RunStandards(ctx, args, rex.CommandConfig{
		Executable: "node", Entry: filepath.Join(installation, "rex-harness", "src", "index.mjs"),
		Root: config.WorkspaceRoot, Output: config.Output, Error: config.Error,
	})
}

func resolveInstallationRoot(executable string) string {
	candidates := []string{filepath.Dir(executable)}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		if dir := filepath.Dir(resolved); dir != candidates[0] {
			candidates = append(candidates, dir)
		}
	}
	for _, start := range candidates {
		if root, ok := findRootByMarker(start, filepath.Join("rex-harness", "src", "index.mjs")); ok {
			return root
		}
	}
	for _, start := range candidates {
		if root, ok := findRootByMarker(start, filepath.Join("scripts", "aios-standards.mjs")); ok {
			return root
		}
	}
	for _, start := range candidates {
		if root, ok := inferRootFromLayout(start); ok {
			return root
		}
	}
	return filepath.Clean(filepath.Join(candidates[0], "..", "..", ".."))
}

func findRootByMarker(start, relMarker string) (string, bool) {
	dir := filepath.Clean(start)
	for {
		if info, err := os.Stat(filepath.Join(dir, relMarker)); err == nil && !info.IsDir() {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func inferRootFromLayout(dir string) (string, bool) {
	clean := filepath.Clean(dir)
	parent := filepath.Dir(clean)
	grandparent := filepath.Dir(parent)
	if filepath.Base(parent) == "native" && filepath.Base(grandparent) == "dist" {
		return filepath.Dir(grandparent), true
	}
	if filepath.Base(clean) == "native" && filepath.Base(parent) == "dist" {
		return grandparent, true
	}
	return "", false
}
