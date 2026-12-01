package entry

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func (port *ConfigurationPort) ResolveTargets(ctx context.Context, raw []byte) ([]byte, error) {
	result := v.NewObject(v.Field("targets", v.NewArray()), v.Field("skipped", v.NewArray()))
	request, err := c.ClosedRequest(raw, "targets", "rootDir", "projectRoot", "homeDir", "env", "clientHomeOverrides")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	root, err := c.AbsoluteField(request, "rootDir")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	project, err := c.AbsoluteField(request, "projectRoot")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	home, err := c.AbsoluteField(request, "homeDir")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	env, err := c.StringMap(request, "env")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	overrides, err := c.StringMap(request, "clientHomeOverrides")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	if err = ctx.Err(); err != nil {
		return c.ByteResponse("targets", result, err)
	}
	homes := ClientHomes(Invocation{HomeDir: home, Env: env})
	for client, value := range overrides {
		value = strings.TrimSpace(value)
		if value == "~" {
			value = home
		} else if strings.HasPrefix(value, "~/") || strings.HasPrefix(value, "~\\") {
			value = filepath.Join(home, value[2:])
		} else if value != "" && !filepath.IsAbs(value) {
			value = filepath.Join(project, value)
		}
		homes[client] = value
	}
	catalog := port.service.Catalog.(*c.DeclaredCatalog)
	targets, skipped, err := catalog.BrowserTargets(root, project, homes, filesystem.Exists)
	if err == nil {
		result.Set("targets", targets)
		result.Set("skipped", skipped)
	}
	return c.ByteResponse("targets", result, err)
}
func (port *ConfigurationPort) IsVolatileRoot(ctx context.Context, raw []byte) ([]byte, error) {
	result := v.NewObject(v.Field("volatile", v.NewBool(false)), v.Field("reason", v.NewString("")))
	request, err := c.ClosedRequest(raw, "volatility", "path", "rootDir", "tmpDir", "env")
	if err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	candidate, err := c.AbsoluteField(request, "path")
	if err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	if _, err = c.AbsoluteField(request, "rootDir"); err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	tmp, err := c.AbsoluteField(request, "tmpDir")
	if err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	env, err := c.StringMap(request, "env")
	if err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	if err = ctx.Err(); err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	volatile := filesystem.IsVolatileRoot(candidate, tmp, env)
	reason := "persistent-root"
	if volatile {
		reason = "volatile-root"
	}
	result.Set("volatile", v.NewBool(volatile))
	result.Set("reason", v.NewString(reason))
	return c.ByteResponse("volatility", result, nil)
}
func (port *ConfigurationPort) NormalizeMCPEntry(ctx context.Context, raw []byte) ([]byte, error) {
	result := v.NewObject()
	request, err := c.ClosedRequest(raw, "normalize", "clientId", "entry")
	if err != nil {
		return c.ByteResponse("normalize", result, err)
	}
	client := request.Get("clientId")
	if client.Kind != v.String {
		return c.ByteResponse("normalize", result, c.Failure("INVALID_REQUEST", "clientId must be a canonical string", 400))
	}
	if err = ctx.Err(); err == nil {
		var entry *v.Value
		entry, err = c.NormalizeBrowserEntry(client.Text, request.Get("entry"))
		if err == nil {
			result.Set("entry", entry)
		}
	}
	return c.ByteResponse("normalize", result, err)
}
