package routing

import (
	"context"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"strings"
)

// PromptSection renders declared routing facts. Presentation is never parsed as
// executable argv; client defaults come from Execution's canonical catalogue.
func PromptSection(ctx context.Context, raw []byte, clients ClientRegistry) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	route, err := p.Parse(raw)
	if err != nil {
		return "", err
	}
	kind := id(p.First(route.Get("taskType"), route.Get("resolvedType")))
	model := id(route.Get("modelId"))
	if kind == "" || model == "" {
		return "", nil
	}
	provider, client := id(route.Get("provider")), str(route.Get("clientId"))
	if client == "" && clients != nil {
		view, err := clients.Presentation(ctx, provider, "")
		if err != nil {
			return "", err
		}
		client = view.Client
	}
	orUnknown := func(s string) string {
		if s == "" {
			return "unknown"
		}
		return s
	}
	lines := []string{"## Model Router", "- role=" + orUnknown(id(route.Get("role"))), "- taskType=" + kind, "- modelId=" + model, "- provider=" + orUnknown(provider), "- clientId=" + orUnknown(client)}
	for _, key := range []string{"reason", "cliCommand"} {
		if value := str(route.Get(key)); value != "" {
			lines = append(lines, "- "+key+"="+value)
		}
	}
	return strings.Join(lines, "\n"), nil
}
