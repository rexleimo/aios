package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// RouteRequest contains resolved business inputs. Client/provider interpretation,
// prompt-trigger parsing and transport presentation stay with the outer caller.
type RouteRequest struct {
	Mode          string  `json:"routeMode"`
	ExecutionMode string  `json:"executionMode"`
	Options       Options `json:"options"`
}

type RouteResponse struct {
	ExitCode                 int
	Output, ProtocolOutput   string
	RouteMode, ExecutionMode string
	Report                   map[string]any
}

type RouteConfig struct {
	Enabled   bool
	Subagent  Application
	Groupchat *Application
}

// RouteHandler is an inward Team API: it imports neither Execution nor its
// adapters. An outer composition root supplies actual application owners.
type RouteHandler struct{ config RouteConfig }

func NewRouteHandler(config RouteConfig) (*RouteHandler, error) {
	if config.Enabled && config.Subagent.Host == nil {
		return nil, errors.New("enabled Team route requires the canonical application host")
	}
	return &RouteHandler{config: config}, nil
}

func (h *RouteHandler) Handle(ctx context.Context, request RouteRequest) (RouteResponse, error) {
	if err := ctx.Err(); err != nil {
		return RouteResponse{}, err
	}
	if h == nil || !h.config.Enabled {
		return RouteResponse{}, errors.New("Team routed application is disabled")
	}
	if request.Mode != "team" && request.Mode != "subagent" {
		return RouteResponse{}, fmt.Errorf("unsupported Team routed mode: %s", request.Mode)
	}
	if request.ExecutionMode != "live" && request.ExecutionMode != "dry-run" {
		return RouteResponse{}, errors.New("Team route executionMode must be live or dry-run")
	}
	response := RouteResponse{RouteMode: request.Mode, ExecutionMode: request.ExecutionMode}
	options := request.Options
	options.Mode, options.Dispatch, options.Preflight = request.ExecutionMode, "local", "auto"
	options.Format, options.JSON = "json", true
	if options.Mode == "live" && strings.TrimSpace(options.PlanPath) == "" {
		// The original routed entry refuses this before orchestration effects.
		response.ExitCode = 1
		response.Output = "[workflow] live routed execution requires a persisted policy plan."
		response.ProtocolOutput = response.Output
		return response, nil
	}
	app := h.config.Subagent
	if request.Mode == "team" && request.ExecutionMode == "live" {
		if h.config.Groupchat == nil {
			return response, errors.New("canonical groupchat routed application binding unavailable")
		}
		app = *h.config.Groupchat
	}
	result, err := app.Orchestrate(ctx, options)
	if err != nil {
		// Preserve original typed owner errors, including publication transaction
		// identity. This handler never replays or ingests a Provider response.
		return response, err
	}
	encoded, err := p.MarshalIndentJSONValue(result.Report, "", "  ")
	if err != nil {
		return response, err
	}
	response.ExitCode, response.Report = result.ExitCode, result.Report
	response.Output = string(encoded)
	response.ProtocolOutput = response.Output
	return response, nil
}
