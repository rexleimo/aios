package observer

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"path/filepath"
)

// Use the actual Execution/Memo composition, including its required SQLite
// index factory. The independent reader owns and closes its own connection.
func (h *Host) data() (*lifecycle.Context, error) {
	owner := &lifecycle.Context{Workspace: h.Setup.Workspace, CallerCWD: h.Setup.Workspace, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": filepath.Join(h.Setup.Workspace, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
	if err := owner.Open(); err != nil {
		return nil, err
	}
	return owner, nil
}
