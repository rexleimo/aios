package observer

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"os"
	"path/filepath"
)

// Session preparation is an explicit fixture seed, completed before observing
// dispatch effects. Runtime persistence retains its existing session contract.
func (h *Host) prepare(ctx context.Context, request observation, fixture scenario.PreparedCase) error {
	if request.Op == "invoke-client" {
		return validatePrivateClients(h.Setup, fixture)
	}
	if request.Op == "pi-rpc" {
		fixture.Invocations = []execution.InvocationInput{{Caller: fixture.PiInvocation.Caller}}
		return validatePrivateClients(h.Setup, fixture)
	}
	if request.Op == "workflow-bind" && fixture.RescaffoldReadonly {
		dir := filepath.Join(h.Setup.Workspace, ".aios", "planning")
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		file, err := os.OpenFile(filepath.Join(dir, "active.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, writeErr := file.WriteString("null\n")
		closeErr := file.Close()
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}
	if request.Op != "persist-dispatch" || fixture.Session == "" {
		return nil
	}
	owner, err := h.data()
	if err != nil {
		return err
	}
	defer owner.Close()
	_, err = owner.Data.CreateSession(ctx, contextdb.Record{"sessionId": fixture.Session, "agent": "team-scenario-observer", "project": "original-finite-scenario", "goal": "owned fixture setup before actual dispatch persistence", "tags": []string{"finite-setup"}})
	return err
}
