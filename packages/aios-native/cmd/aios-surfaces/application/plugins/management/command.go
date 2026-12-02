// Package management owns the public plugin command sequence. Filesystem and
// contribution persistence are supplied independently from registry decisions.
package management

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins"
)

func trimSpace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff' })
}

type Request struct {
	Action, ID, Directory, Source, Ref string
}
type Store interface {
	Registry(context.Context, bool) (*v.Value, error)
	Manifest(context.Context, string) (*v.Value, error)
	WriteRegistry(context.Context, *v.Value) error
	Apply(context.Context) (*v.Value, error)
	Remove(context.Context, string) (*v.Value, error)
}
type SourceInstaller interface {
	Install(context.Context, Request) (*v.Value, error)
}
type ProviderQuery interface {
	Query(context.Context, string) (*v.Value, error)
}
type Service struct {
	Store     Store
	Sources   SourceInstaller
	Providers ProviderQuery
}

// Execute preserves the historical ignored registry-write outcome. Callers
// observe durable effects separately; a success response is not a commit proof.
func (s Service) Execute(ctx context.Context, r Request) (*v.Value, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.Store == nil {
		return nil, fmt.Errorf("native plugin store unavailable")
	}
	switch r.Action {
	case "list":
		plugins, err := s.Store.Registry(ctx, false)
		if err != nil {
			return nil, err
		}
		return v.NewObject(v.Field("plugins", plugins)), nil
	case "install", "add":
		if r.Source != "" {
			if s.Sources == nil {
				return nil, fmt.Errorf("native pinned plugin source installer unavailable")
			}
			value, err := s.Sources.Install(ctx, r)
			if err != nil {
				return nil, err
			}
			applied, err := s.Store.Apply(ctx)
			if err != nil {
				return nil, err
			}
			value.Set("applied", applied)
			return value, nil
		}
		return s.install(ctx, r)
	case "remove", "enable", "disable":
		return s.mutate(ctx, r)
	case "providers", "models":
		if s.Providers == nil {
			return nil, fmt.Errorf("native plugin provider registry owner unavailable")
		}
		return s.Providers.Query(ctx, r.Action)
	default:
		quoted, _ := v.NewString(r.Action).Encode("", false)
		return nil, fmt.Errorf("unknown plugin action %s", quoted)
	}
}
func (s Service) install(ctx context.Context, r Request) (*v.Value, error) {
	id, dir := trimSpace(r.ID), trimSpace(r.Directory)
	if id == "" || dir == "" {
		return nil, fmt.Errorf("install requires --id and --dir")
	}
	manifest, err := s.Store.Manifest(ctx, dir)
	if err != nil {
		return nil, err
	}
	if manifest.Get("id").Text != id {
		return nil, fmt.Errorf("manifest id %s != requested %s", manifest.Get("id").Text, id)
	}
	doc, err := s.Store.Registry(ctx, true)
	if err != nil {
		return nil, err
	}
	changed, err := p.ChangeRegistry(doc, "add", id, dir)
	if err != nil {
		return nil, err
	}
	_ = s.Store.WriteRegistry(ctx, changed.Get("plugins"))
	applied, err := s.Store.Apply(ctx)
	if err != nil {
		return nil, err
	}
	return v.NewObject(v.Field("installed", v.NewString(id)), v.Field("manifest", v.NewString(dir)), v.Field("contributes", manifest.Get("contributes")), v.Field("applied", applied)), nil
}
func (s Service) mutate(ctx context.Context, r Request) (*v.Value, error) {
	id := trimSpace(r.ID)
	if id == "" {
		return nil, fmt.Errorf("plugin id is required")
	}
	doc, err := s.Store.Registry(ctx, true)
	if err != nil {
		return nil, err
	}
	changed, err := p.ChangeRegistry(doc, r.Action, id, "")
	if err != nil {
		return nil, err
	}
	_ = s.Store.WriteRegistry(ctx, changed.Get("plugins"))
	var applied *v.Value
	if r.Action == "remove" {
		applied, err = s.Store.Remove(ctx, id)
	} else {
		applied, err = s.Store.Apply(ctx)
	}
	if err != nil {
		return nil, err
	}
	return v.NewObject(v.Field("id", v.NewString(id)), v.Field("enabled", v.NewBool(r.Action == "enable")), v.Field("applied", applied)), nil
}
