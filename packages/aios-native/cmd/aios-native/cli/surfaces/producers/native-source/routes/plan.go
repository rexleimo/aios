package routes

import (
	"context"
	"fmt"
	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	entry "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	"path/filepath"
	"strings"
)

type Bind func(context.Context, string, []string) (string, error)

func Plan(ctx context.Context, root, target, home string, homes, env map[string]string, client catalog.Client, bind Bind) ([]p.Operation, error) {
	definitions, err := Load(root)
	if err != nil {
		return nil, err
	}
	layout, ok := definitions.Layouts[client.ID]
	if !ok {
		return nil, nil
	}
	resolved := entry.ClientHomes(entry.Invocation{HomeDir: home, Env: env, ClientHomeOverrides: homes})
	clientHome := resolved[client.ID]
	if !filepath.IsAbs(clientHome) {
		return nil, fmt.Errorf("missing absolute home directory for %s", client.ID)
	}
	out := []p.Operation{}
	for _, definition := range definitions.Commands {
		command := ""
		switch definition.Route {
		case "single", "plan":
		default:
			args := Arguments(client, layout, definition.Route)
			if bind == nil {
				// The release installer still writes these launchers. Render their
				// exact text for inspection without invoking the compatibility runtime.
				parts := []string{"node", ShellArg(filepath.Join(root, "scripts", "ctx-agent.mjs"))}
				for _, arg := range args {
					parts = append(parts, ShellArg(arg))
				}
				command = strings.Join(parts, " ")
			} else {
				command, err = bind(ctx, "ctx-agent", args)
				if err != nil {
					return nil, err
				}
			}
		}
		body := Render(client.ID, layout, definition, command)
		if bind != nil && definition.Route == "single" {
			command, err = bind(ctx, "plan", []string{"auto-gate", "--task", "<task arguments>", "--client", client.ID})
			if err != nil {
				return nil, err
			}
			body = strings.ReplaceAll(body, `aios plan auto-gate --task "<task arguments>" --client `+client.ID, command)
		}
		if bind != nil && definition.Route == "plan" {
			command, err = bind(ctx, "plan", []string{"start", "--title", "<short-title>", "--task", "<task arguments>", "--client", client.ID})
			if err != nil {
				return nil, err
			}
			body = strings.ReplaceAll(body, `aios plan start --title "<short-title>" --task "<task arguments>" --client `+client.ID, command)
			command, err = bind(ctx, "plan", []string{"set-status", "--status", "done"})
			if err != nil {
				return nil, err
			}
			body = strings.ReplaceAll(body, "aios plan set-status --status done", command)
		}
		file := filepath.Join(clientHome, layout.CommandDir, definition.Route+"."+layout.Extension)
		// Client homes and the diagnosed workspace can live on different volumes.
		if relative, err := filepath.Rel(target, file); err == nil {
			file = relative
		}
		out = append(out, p.Operation{Kind: FileKind, TargetPath: file, Content: v.NewString(body)})
	}
	return out, nil
}
