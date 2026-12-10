// Package nativesource plans canonical client projections; existing application owns effects.
package nativesource

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	agents "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/agents"
	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	emit "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/emit"
	routes "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/routes"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

type CommandID string
type Command struct {
	Executable string
	Args       []string
}
type Runtime interface {
	Resolve(context.Context, CommandID, []string) (Command, error)
}
type Config struct {
	SourceRoot, TargetRoot, Home string
	Homes                        map[string]string
	Environment                  map[string]string
	Runtime                      Runtime
}
type Source struct{ config Config }

func New(c Config) (*Source, error) {
	if !filepath.IsAbs(c.SourceRoot) || !filepath.IsAbs(c.TargetRoot) {
		return nil, fmt.Errorf("native source and target roots must be absolute")
	}
	if c.Home == "" {
		var err error
		c.Home, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
	}
	clone := func(input map[string]string) map[string]string {
		out := map[string]string{}
		for key, value := range input {
			out[key] = value
		}
		return out
	}
	c.Homes = clone(c.Homes)
	if c.Environment == nil {
		c.Environment = map[string]string{}
		for _, row := range os.Environ() {
			key, value, ok := strings.Cut(row, "=")
			if ok {
				c.Environment[key] = value
			}
		}
	} else {
		c.Environment = clone(c.Environment)
	}
	return &Source{config: c}, nil
}

func (s *Source) Plan(ctx context.Context, o l.Options, mode string) ([]p.ClientProjection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if mode != "install" && mode != "uninstall" {
		return nil, fmt.Errorf("native projection mode must be install or uninstall")
	}
	manifest, err := catalog.Load(s.config.SourceRoot)
	if err != nil {
		return nil, err
	}
	return s.plan(ctx, manifest, o, mode, false)
}

func (s *Source) plan(ctx context.Context, manifest *catalog.Manifest, o l.Options, mode string, legacy bool) ([]p.ClientProjection, error) {
	clients, err := manifest.Select(o.Client, "native")
	if err != nil {
		return nil, err
	}
	selected := []catalog.Client{}
	seen := map[string]bool{}
	for _, client := range clients {
		entry, ok := manifest.Entries[client.ID]
		if !ok {
			return nil, fmt.Errorf("native manifest missing client entry: %s", client.ID)
		}
		if seen[entry.MetadataRoot] {
			continue
		}
		seen[entry.MetadataRoot] = true
		selected = append(selected, client)
	}
	plans := []p.ClientProjection{}
	for _, client := range selected {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		operations, targets, err := emit.Render(s.config.SourceRoot, client, selected, s.config.Environment)
		if err != nil {
			return nil, err
		}
		for i := range operations {
			if !legacy && strings.HasPrefix(operations[i].Kind, "json-") {
				operations[i].Content, err = s.bindRuntime(ctx, operations[i].Content)
				if err != nil {
					return nil, err
				}
			}
		}
		entry := manifest.Entries[client.ID]
		// Native uninstall leaves role files to the separate agents component,
		// matching syncNativeEnhancementsUnlocked's install-only agent step.
		if mode == "install" && client.Has("agents") {
			extra, err := agents.Plan(s.config.SourceRoot, s.config.TargetRoot, client, manifest.Clients, mode)
			if err != nil {
				return nil, err
			}
			operations = append(operations, extra...)
		}
		var bind routes.Bind = func(ctx context.Context, id string, args []string) (string, error) {
			return s.command(ctx, CommandID(id), args)
		}
		if legacy {
			bind = nil
		}
		extra, err := routes.Plan(ctx, s.config.SourceRoot, s.config.TargetRoot, s.config.Home, s.config.Homes, s.config.Environment, client, bind)
		if err != nil {
			return nil, err
		}
		operations = append(operations, extra...)
		for _, operation := range operations {
			if strings.HasPrefix(operation.Kind, "canonical-") {
				if _, err := p.Render("", false, operation, false, p.Repair{}); err != nil {
					return nil, fmt.Errorf("native projection application capability unavailable for %s: %w", operation.Kind, err)
				}
			}
		}
		plans = append(plans, p.ClientProjection{Client: client.ID, Request: p.Request{RootDir: s.config.TargetRoot, Client: client.ID, Tier: entry.Tier, Mode: mode, MetadataPath: filepath.Join(s.config.TargetRoot, entry.MetadataRoot, ".aios-native-sync.json"), Operations: operations, ManagedTargets: targets, DryRun: o.DryRun}})
	}
	return plans, nil
}
