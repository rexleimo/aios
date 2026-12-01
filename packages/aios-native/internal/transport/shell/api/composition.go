package api

import (
	"context"
	"net/http"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/actions"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/manage"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/mcp"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/memory"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/sessions"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/settings"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

type Config struct {
	Root, Home, GatewayStateDirectory string
	Env                               func(string) string
	Capability                        capability.Port
	Documents                         settings.Documents
	Compare                           func(string, string) int
	Axes                              func(context.Context) ([]string, error)
	VerifyStatus                      func(context.Context) error
	SearchEntry                       func() (any, error)
	ClearSnapshots                    func()
	GatewayHandlers                   GatewayHandlers
}

// Gateway owns these seven methods. Surfaces mounts exact accepted handlers;
// it never copies model registry, routing or gateway control business policy.
type GatewayHandlers struct {
	ModelRouting, Decisions, Gateway, Models http.Handler
}

func gatewayHandler(owner http.Handler) http.Handler {
	if owner != nil {
		return owner
	}
	// Missing peers remain explicit unavailable applications. Trust checks still
	// precede dispatch, and no missing owner produces an empty success response.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wire.JSON(w, http.StatusServiceUnavailable, map[string]string{"error": "gateway-unavailable", "detail": "canonical Gateway HTTP owner unavailable"}, true)
	})
}

// Compose binds all fourteen concrete Go HTTP applications. Missing peer ports
// retain explicit unavailable responses; that is never readiness or a success.
func Compose(c Config) (http.Handler, error) {
	store := sessions.Store{Root: c.Root, Home: c.Home, Env: c.Env, Compare: c.Compare}
	previews := mcp.NewPreviews()
	return New(Handlers{
		Actions: actions.Handler{Root: c.Root, Capability: c.Capability, ClearSnapshots: c.ClearSnapshots}, Clients: clients.Handler{Capability: c.Capability},
		HostCapabilities: settings.Host{Root: c.Root, Documents: c.Documents, Compare: c.Compare, Axes: c.Axes, VerifyStatus: c.VerifyStatus}, ModelRouting: gatewayHandler(c.GatewayHandlers.ModelRouting),
		Manage: manage.Handler{Capability: c.Capability}, MCPPresets: mcp.Preset{Entry: c.SearchEntry}, MCP: mcp.Handler{Root: c.Root, Capability: c.Capability, Previews: previews}, Memory: memory.Handler{Capability: c.Capability},
		Decisions: gatewayHandler(c.GatewayHandlers.Decisions), Gateway: gatewayHandler(c.GatewayHandlers.Gateway), Models: gatewayHandler(c.GatewayHandlers.Models),
		SessionList: http.HandlerFunc(store.ListHTTP), SessionExport: http.HandlerFunc(store.ExportHTTP), SessionTrash: http.HandlerFunc(store.TrashHTTP),
	})
}
