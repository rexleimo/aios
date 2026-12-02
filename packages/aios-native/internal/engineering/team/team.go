// Package team exposes collaboration applications with canonical owner bindings.
package team

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type Options = application.Options
type Preparation = application.Preparation
type HostPort = application.HostPort
type EvidencePort = application.EvidencePort
type Application = application.Application
type RouteRequest = application.RouteRequest
type RouteResponse = application.RouteResponse
type RouteConfig = application.RouteConfig
type RouteHandler = application.RouteHandler

func NewRouteHandler(config RouteConfig) (*RouteHandler, error) {
	return application.NewRouteHandler(config)
}

type Result = application.Result

func NormalizeWork(input Options, env map[string]string) (Options, error) {
	return application.NormalizeWork(input, env)
}
func NormalizeWorkValue(raw, env p.Value) (p.Value, error) {
	return application.NormalizeWorkValue(raw, env)
}
func Simulate(plan dag.Plan, dispatch dag.Dispatch) []dag.Run {
	return application.Simulate(plan, dispatch)
}
