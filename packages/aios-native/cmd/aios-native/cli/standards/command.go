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

func Run(ctx context.Context, args []string, config Config) error {
	installation := os.Getenv("AIOS_ROOT_DIR")
	if installation == "" {
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		installation = filepath.Join(filepath.Dir(executable), "..", "..")
	}
	return rex.RunStandards(ctx, args, rex.CommandConfig{
		Executable: "node", Entry: filepath.Join(installation, "rex-harness", "src", "index.mjs"),
		Root: config.WorkspaceRoot, Output: config.Output, Error: config.Error,
	})
}
