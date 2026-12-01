// Package plugin binds the project-local plugin CLI to native storage.
package plugin

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	a "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/plugins"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	m "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/management"
	w "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/wire/cli"
)

type Config struct {
	ProjectRoot string
	Service     *m.Service
}
type ExitError struct{}

func (ExitError) Error() string { return "" }
func (ExitError) ExitCode() int { return 1 }
func Run(ctx context.Context, args []string, output io.Writer, c Config) error {
	p, err := w.ParsePlugin(args)
	if err != nil {
		return err
	}
	if p.Help {
		_, err = fmt.Fprintln(output, "Usage: aios plugin <list|install|add|remove|enable|disable|providers|models> [options]")
		return err
	}
	root := c.ProjectRoot
	if p.ProjectRoot != "" {
		root, err = filepath.Abs(p.ProjectRoot)
		if err != nil {
			return err
		}
	}
	service := m.Service{Store: a.New(root)}
	if c.Service != nil {
		service = *c.Service
	}
	value, operationErr := service.Execute(ctx, p.Request)
	if operationErr != nil {
		value = v.NewObject(v.Field("error", v.NewString(operationErr.Error())))
	}
	if p.JSON || operationErr != nil {
		result := v.NewObject(v.Field("ok", v.NewBool(operationErr == nil)))
		for _, key := range value.Keys() {
			result.Set(key, value.Get(key))
		}
		raw, err := result.Encode("  ", false)
		if err != nil {
			return err
		}
		if _, err = output.Write(append(raw, '\n')); err != nil {
			return err
		}
	} else {
		switch p.Request.Action {
		case "list":
			entries := value.Get("plugins").Items
			if len(entries) == 0 {
				_, err = fmt.Fprintf(output, "No plugins installed.\nRegistry: %s\n", filepath.Join(root, "config/plugins.json"))
			} else {
				_, err = fmt.Fprintln(output, "Installed plugins:")
				for _, entry := range entries {
					if err != nil {
						break
					}
					_, err = fmt.Fprintf(output, "  %s  enabled\n      manifest  %s\n", entry.Get("id").Text, entry.Get("manifest").Text)
				}
			}
		case "install", "add":
			if p.Request.Source != "" {
				_, err = fmt.Fprintf(output, "Installed plugin %s from %s at %s.\nManifest: %s\n重启 gateway / 刷新 console 让 contributions 生效。\n", value.Get("id").Text, value.Get("source").Text, value.Get("commit").Text, value.Get("manifest").Text)
			} else {
				_, err = fmt.Fprintf(output, "Installed plugin %s (%s).\n重启 gateway / 刷新 console 让 contributions 生效。\n", value.Get("installed").Text, value.Get("manifest").Text)
			}
		case "remove", "enable", "disable":
			verb := map[string]string{"remove": "removed", "enable": "enabled", "disable": "disabled"}[p.Request.Action]
			_, err = fmt.Fprintf(output, "%s %s.\n", value.Get("id").Text, verb)
		case "providers", "models":
			_, err = fmt.Fprintf(output, "Real %s from model registry:\n", p.Request.Action)
			for _, item := range value.Get(p.Request.Action).Items {
				if err != nil {
					break
				}
				provider := item.Get("provider")
				if !provider.Truthy() {
					provider = item.Get("baseUrl")
				}
				label := ""
				if provider.Truthy() {
					label = provider.CoerceString()
				}
				count := ""
				if current := item.Get("modelCount"); current != nil && current.Kind != v.Undefined {
					count = " (" + current.CoerceString() + " models)"
				}
				_, err = fmt.Fprintf(output, "  %s  %s%s\n", item.Get("id").CoerceString(), label, count)
			}
			for _, item := range value.Get("pluginProviders").Items {
				if err != nil {
					break
				}
				if item.Get("ok").Truthy() {
					length := 0
					if data := item.Get("data"); data != nil && data.Kind == v.Array {
						length = len(data.Items)
					}
					_, err = fmt.Fprintf(output, "  [plugin:%s] %d %s\n", item.Get("plugin").CoerceString(), length, p.Request.Action)
				} else {
					_, err = fmt.Fprintf(output, "  [plugin:%s] error: %s\n", item.Get("plugin").CoerceString(), item.Get("error").CoerceString())
				}
			}
		}
		if err != nil {
			return err
		}
	}
	if operationErr != nil {
		return ExitError{}
	}
	return nil
}
