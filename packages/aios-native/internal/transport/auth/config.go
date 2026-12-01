// Package auth owns Auth MCP handlers and the complete credential CLI business
// surface. Shared mcp owns envelopes, identity, framing and protocol policies.
package auth

import (
	"os"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/credentials"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

type Config struct {
	Credentials credentials.Store
	CDP         cdp.Config
	Env         func(string) string
}

// DefaultConfig selects existing platform/configuration authority, without a
// credential read, browser connection or test-only production override.
func DefaultConfig() Config {
	return Config{Credentials: credentials.SystemStore(), CDP: cdp.Config{URL: os.Getenv("BROWSER_USE_CDP_URL")}, Env: os.Getenv}
}

func (c Config) defaults() Config {
	if c.Credentials == nil {
		c.Credentials = credentials.SystemStore()
	}
	if c.Env == nil {
		c.Env = os.Getenv
	}
	if c.CDP.URL == "" {
		c.CDP.URL = c.Env("BROWSER_USE_CDP_URL")
	}
	return c
}
