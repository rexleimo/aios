package adapters

import (
	"context"

	modelclients "github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/selection"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	plan "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// ModelRouting delegates prepared route/client and argv policy to Gateway's
// canonical selector. Native CLI templates are distinct from workspace registries.
type ModelRouting struct{ service *selection.Service }

var _ phase.RoutingPort = (*ModelRouting)(nil)
var _ phase.ModelArgumentsPort = (*ModelRouting)(nil)

func NewModelRouting(env map[string]string) (*ModelRouting, error) {
	templates, err := selection.DefaultTemplates()
	if err != nil {
		return nil, err
	}
	clients, err := modelclients.New()
	if err != nil {
		return nil, err
	}
	service, err := selection.New(selection.Config{Registry: templates, Templates: templates, Env: env, Clients: clients})
	if err != nil {
		return nil, err
	}
	return &ModelRouting{service: service}, nil
}

func routeValue(job dag.Job) (plan.Value, error) {
	if len(job.Launch.ModelRouting) == 0 {
		return plan.Null(), nil
	}
	return plan.Parse(job.Launch.ModelRouting)
}

func (p *ModelRouting) Client(ctx context.Context, worker string, job dag.Job) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	route, err := routeValue(job)
	if err != nil {
		return "", err
	}
	return p.service.ExecutionClient(ctx, worker, route)
}

func (p *ModelRouting) Arguments(ctx context.Context, client string, job dag.Job) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	route, err := routeValue(job)
	if err != nil {
		return nil, err
	}
	return p.service.Arguments(ctx, client, route)
}
