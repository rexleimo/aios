package auth

import "github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/credentials"

// Tools returns the exact legacy three schemas. Values are fresh per service.
func Tools() []any {
	tool := func(name, description, siteDescription string, account bool) any {
		properties := map[string]any{"site": map[string]any{"type": "string", "enum": append([]string{}, credentials.Sites...), "description": siteDescription}}
		if account {
			properties["account"] = map[string]any{"type": "string", "description": "Account label. Uses 'default' if omitted."}
		}
		return map[string]any{"name": name, "description": description, "inputSchema": map[string]any{"type": "object", "properties": properties, "required": []string{"site"}}}
	}
	return []any{
		tool("browser_login", "Log into a supported site using credentials stored in macOS Keychain. Credentials are NEVER visible to the LLM — they are resolved and injected entirely server-side.", "Target site to log into", true),
		tool("browser_check_auth", "Check whether the browser has an active authenticated session for a site.", "Site to check auth state for", false),
		tool("browser_configure_credentials", "Guide for setting up credentials for a site. Opens the login page for manual authentication. After the user completes login manually, the session is preserved in the browser profile.", "Site to configure credentials for", true),
	}
}
