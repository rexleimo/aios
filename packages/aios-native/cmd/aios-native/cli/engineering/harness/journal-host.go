package harness

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"os"
	"path/filepath"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// journalHost connects public inspection and stop requests to the same ContextDB
// and journal owner used by the runtime. It does not resolve a provider profile
// or acquire authority over any historical process.
func journalHost(workspace string) (*bindings.Host, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	if workspace == "" {
		workspace = cwd
		if configured := text16.TrimSpace(os.Getenv("AIOS_PROJECT_ROOT")); configured != "" {
			if !filepath.IsAbs(configured) {
				configured = filepath.Join(cwd, configured)
			}
			if info, statErr := os.Stat(configured); statErr == nil && info.IsDir() {
				workspace = configured
			}
		}
	}
	installation := text16.TrimSpace(os.Getenv("AIOS_ROOT_DIR"))
	if installation == "" {
		executable, err := os.Executable()
		if err != nil {
			return nil, err
		}
		installation = filepath.Dir(filepath.Dir(filepath.Dir(executable)))
	}
	return bindings.New(bindings.Config{Workspace: workspace, Installation: installation, Caller: execution.LaunchContext{CWD: cwd, InstallRoot: installation, Env: os.Environ()}})
}
