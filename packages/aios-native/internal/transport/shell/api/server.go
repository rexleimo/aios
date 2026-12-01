// Package api mounts the original fourteen Console HTTP route owners. Domain
// applications are concrete Go handlers supplied by the outer composition root;
// Browser/Shell transport never imports a command application or a Node backend.
package api

import (
	"fmt"
	"net/http"
)

type Handlers struct {
	Actions, Clients, HostCapabilities, ModelRouting, Manage, MCPPresets, MCP, Memory http.Handler
	Decisions, Gateway, Models, SessionList, SessionExport, SessionTrash              http.Handler
}
type Route struct {
	Path    string
	Methods []string
	Owner   http.Handler
}

func Routes(h Handlers) []Route {
	return []Route{
		{"/api/actions/{id}", []string{"POST"}, h.Actions},
		{"/api/clients", []string{"GET", "POST"}, h.Clients},
		{"/api/config/host-capabilities", []string{"GET", "PUT"}, h.HostCapabilities},
		{"/api/config/model-routing", []string{"GET", "PUT"}, h.ModelRouting},
		{"/api/manage", []string{"GET", "POST"}, h.Manage},
		{"/api/mcp/presets", []string{"GET"}, h.MCPPresets},
		{"/api/mcp", []string{"GET", "POST", "DELETE"}, h.MCP},
		{"/api/memory", []string{"GET", "POST"}, h.Memory},
		{"/api/model-routing/decisions", []string{"GET"}, h.Decisions},
		{"/api/model-routing/gateway", []string{"GET", "POST"}, h.Gateway},
		{"/api/model-routing/models", []string{"GET", "POST"}, h.Models},
		{"/api/sessions", []string{"GET"}, h.SessionList},
		{"/api/sessions/{id}/export", []string{"GET"}, h.SessionExport},
		{"/api/sessions/{id}", []string{"POST"}, h.SessionTrash},
	}
}
func New(h Handlers) (http.Handler, error) {
	mux := http.NewServeMux()
	for _, route := range Routes(h) {
		if route.Owner == nil {
			return nil, fmt.Errorf("native Console owner unavailable: %s", route.Path)
		}
		for _, method := range route.Methods {
			mux.Handle(method+" "+route.Path, route.Owner)
		}
	}
	return mux, nil
}
