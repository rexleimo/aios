package plugins

import (
	"context"
	"errors"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins"
	gateway "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/gateway"
	g "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
)

// GatewaySnapshot reads one ordered enabled registry and retains individual
// loader failures. It admits declarations only and never executes plugin code.
func (s Store) GatewaySnapshot(ctx context.Context) (gateway.Snapshot, error) {
	result := gateway.Snapshot{Hooks: []gateway.Hook{}, UsageCollectors: []string{}, Loaded: []string{}}
	entries, err := s.Registry(ctx, false)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return result, err
		}
		result.Failed, err = v.NewArray(v.NewObject(v.Field("id", v.NewString("plugins.json")), v.Field("error", v.NewString(err.Error())))).Encode("", false)
		return result, err
	}
	loaded := []p.Installed{}
	failed := v.NewArray()
	for _, entry := range entries.Items {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		id, dir := entry.Get("id").Text, entry.Get("manifest").Text
		manifest, err := s.Manifest(ctx, dir)
		if err != nil {
			failed.Items = append(failed.Items, v.NewObject(v.Field("id", v.NewString(id)), v.Field("error", v.NewString(err.Error()))))
			continue
		}
		loaded = append(loaded, p.Installed{ID: id, Dir: dir, Manifest: manifest})
	}
	declared := p.Dispatch(p.DispatchRequest{Manifests: loaded})
	for _, item := range declared.Get("middlewareHooks").Items {
		result.Hooks = append(result.Hooks, gateway.Hook{ID: item.Get("id").Text, Source: item.Get("source").Text, Name: item.Get("hook").Text})
	}
	for _, item := range declared.Get("usageCollectors").Items {
		result.UsageCollectors = append(result.UsageCollectors, item.Text)
	}
	for _, item := range declared.Get("loaded").Items {
		result.Loaded = append(result.Loaded, item.Text)
	}
	failed.Items = append(failed.Items, declared.Get("failed").Items...)
	result.Failed, err = failed.Encode("", false)
	return result, err
}

// ContributedGatewayHooks binds canonical discovery, fail-open diagnostics,
// ordered middleware and usage aggregation. CLI default remains explicitly off.
func (s Store) ContributedGatewayHooks(ctx context.Context, host g.Host) (*gateway.Hooks, error) {
	snapshot, err := s.GatewaySnapshot(ctx)
	if err != nil {
		return nil, err
	}
	return gateway.ContributedGatewayHooks(snapshot, host), nil
}
