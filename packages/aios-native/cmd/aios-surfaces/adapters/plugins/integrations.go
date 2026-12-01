package plugins

import (
	"context"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	i "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/integrations"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins"
)

func emptyIntegrations() *v.Value {
	return v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("integrations", v.NewObject()))
}
func (s Store) readOr(name string, fallback *v.Value) *v.Value {
	value, err := s.read(name, fallback)
	if err != nil {
		return fallback.Clone()
	}
	return value
}
func (s Store) sources() *v.Value {
	value := s.readOr("config/plugin-integration-sources.json", v.NewObject())
	if value.Kind != v.Object {
		return v.NewObject()
	}
	return value
}

// WriteIntents retains the original two-write ordering and ignored-write debt.
// A first failure prevents the second write; no rollback or retry is introduced.
func (s Store) WriteIntents(intents *v.Value) *v.Value {
	doc := s.readOr("config/integrations.json", emptyIntegrations())
	entries := v.NewObject()
	for _, key := range doc.Get("integrations").Keys() {
		entries.Set(key, doc.Get("integrations").Get(key).Clone())
	}
	sources := s.sources()
	for _, intent := range intents.Items {
		id := intent.Get("id").Text
		entries.Set(id, intent.Get("normalized").Clone())
		sources.Set(id, intent.Get("source").Clone())
	}
	validated, err := i.NormalizeRegistry(v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("integrations", entries)))
	if err != nil {
		return v.NewObject(v.Field("written", v.NewArray()), v.Field("error", v.NewString(err.Error())))
	}
	if s.atomic("config/integrations.json", validated, true) == nil {
		_ = s.atomic("config/plugin-integration-sources.json", sources, true)
	}
	written := v.NewArray()
	for _, intent := range intents.Items {
		written.Items = append(written.Items, intent.Get("id").Clone())
	}
	return v.NewObject(v.Field("written", written))
}
func (s Store) Apply(ctx context.Context) (*v.Value, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dispatched := p.Dispatch(p.DispatchRequest{Manifests: s.installed(ctx), ValidateIntegration: i.NormalizeEntry})
	written := s.WriteIntents(dispatched.Get("integrationIntents"))
	count := s.writeViews(ctx)
	return v.NewObject(v.Field("panels", v.NewNumber(float64(count))), v.Field("integrations", written.Get("written")), v.Field("integrationErrors", dispatched.Get("integrationErrors")), v.Field("failedPlugins", dispatched.Get("failed"))), nil
}
func (s Store) Remove(ctx context.Context, id string) (*v.Value, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	doc := s.readOr("config/integrations.json", emptyIntegrations())
	sources := s.sources()
	entries, nextSources := v.NewObject(), v.NewObject()
	removed := v.NewArray()
	for _, key := range doc.Get("integrations").Keys() {
		if source := sources.Get(key); source != nil && source.Kind == v.String && source.Text == id {
			continue
		}
		entries.Set(key, doc.Get("integrations").Get(key).Clone())
		if source := sources.Get(key); source.Truthy() {
			nextSources.Set(key, source.Clone())
		}
	}
	for _, key := range sources.Keys() {
		source := sources.Get(key)
		if source.Kind == v.String && source.Text == id {
			removed.Items = append(removed.Items, v.NewString(key))
		}
	}
	if s.atomic("config/integrations.json", v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("integrations", entries)), true) == nil {
		_ = s.atomic("config/plugin-integration-sources.json", nextSources, true)
	}
	return v.NewObject(v.Field("removedIntegrations", removed), v.Field("panels", v.NewNumber(float64(s.writeViews(ctx))))), nil
}
