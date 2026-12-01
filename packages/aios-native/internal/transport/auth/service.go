package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/browser"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/credentials"
	p "github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/presentation"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

// NewService leaves shared wire policy to the parent MCP owner. Its construction
// never queries Keychain/CDP, so initialize/list/configure work on every platform.
func NewService(config Config) (mcp.Service, error) {
	config = config.defaults()
	return mcp.Service{Name: "aios-auth-tools", Version: "0.1.0", ProtocolVersion: "2025-03-26", Profile: mcp.AuthProfile, Tools: Tools(), Call: func(ctx context.Context, name string, raw json.RawMessage) (any, *mcp.RPCError) {
		return call(ctx, config, name, raw)
	}}, nil
}

func content(text string) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text16.String(text)}}}
}

func jsonResult(value p.Object) map[string]any { return content(p.JSON(value)) }
func toolError(message string) map[string]any {
	result := content(message)
	result["isError"] = true
	return result
}

func failure(message string) map[string]any {
	return jsonResult(p.Object{{Name: "status", Value: "error"}, {Name: "message", Value: message}})
}

func call(parent context.Context, config Config, name string, raw json.RawMessage) (any, *mcp.RPCError) {
	if name != "browser_login" && name != "browser_check_auth" && name != "browser_configure_credentials" {
		return toolError("Unknown tool: " + name), nil
	}
	args := map[string]any{}
	if len(raw) != 0 {
		value, err := text16.Decode(raw)
		var ok bool
		args, ok = value.(map[string]any)
		if err != nil || !ok || args == nil {
			return nil, &mcp.RPCError{Code: -32602, Message: "Invalid tool arguments"}
		}
	}
	site, account := "", "default"
	if value, exists := args["site"]; exists {
		var ok bool
		site, ok = value.(string)
		if !ok {
			return nil, &mcp.RPCError{Code: -32602, Message: "Invalid tool arguments"}
		}
	}
	if name != "browser_check_auth" {
		if value, exists := args["account"]; exists {
			var ok bool
			account, ok = value.(string)
			if !ok {
				return nil, &mcp.RPCError{Code: -32602, Message: "Invalid tool arguments"}
			}
		}
	}
	policy, ok := browser.Site(site)
	if !ok {
		message := "Unsupported site: " + site
		if name == "browser_login" {
			message += ". Supported: " + strings.Join(credentials.Sites, ", ")
		}
		return toolError(message), nil
	}
	if name == "browser_configure_credentials" {
		message := fmt.Sprintf("To configure credentials for %s/%s:\n1. Run: node scripts/aios-cred.mjs set-username %s <your-username>\n2. Run: node scripts/aios-cred.mjs set %s %s <your-password>\n3. Or complete login manually at: %s", site, account, site, site, account, policy.LoginURL)
		if account != "default" {
			message = fmt.Sprintf("To configure credentials for %s/%s:\n1. Set AIOS_CRED_%s_USERNAME in the Auth server environment to <your-username>.\n2. Run: node scripts/aios-cred.mjs set %s <account> <your-password> (use the exact account label from the account field; use \"\" for an empty label)\n3. Or complete login manually at: %s", site, account, strings.ToUpper(site), site, policy.LoginURL)
		}
		return jsonResult(p.Object{{Name: "status", Value: "human_action_required"}, {Name: "message", Value: message}, {Name: "login_url", Value: policy.LoginURL}, {Name: "site", Value: site}, {Name: "account", Value: account}}), nil
	}
	duration := 30 * time.Second
	if name == "browser_check_auth" {
		duration = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, duration)
	defer cancel()
	key := credentials.Key{Site: site, Account: account, Kind: credentials.Password}
	has, err := config.Credentials.Exists(ctx, key)
	if err != nil {
		return failure(credentials.Message(err)), nil
	}
	user, err := username(ctx, config, key)
	if err != nil {
		return failure(credentials.Message(err)), nil
	}
	if name == "browser_check_auth" {
		state := browser.Check(ctx, config.CDP, policy)
		var text any
		if user.Present {
			text = user.Text
		}
		return jsonResult(p.Object{{Name: "site", Value: site}, {Name: "auth_state_class", Value: state}, {Name: "has_credentials_configured", Value: has}, {Name: "username", Value: text}, {Name: "login_url", Value: policy.LoginURL}}), nil
	}
	base := p.Object{{Name: "status", Value: "reauth_required"}, {Name: "auth_state_class", Value: "login_required"}, {Name: "requireHumanReauth", Value: true}}
	if !has {
		var value any
		if user.Present {
			value = user.Text
		}
		base = append(base, p.Field{Name: "message", Value: fmt.Sprintf("No credentials for %s/%s. Use browser_configure_credentials or log in manually.", site, account)}, p.Field{Name: "has_username", Value: user.Present}, p.Field{Name: "username", Value: value})
		return jsonResult(base), nil
	}
	password, err := config.Credentials.Read(ctx, key)
	if err != nil {
		return failure(credentials.Message(err)), nil
	}
	if !password.Present || password.Text == "" || user.Text == "" {
		return jsonResult(append(base, p.Field{Name: "message", Value: fmt.Sprintf("Missing username or password for %s/%s. Re-run aios cred set.", site, account)})), nil
	}
	state, err := browser.Login(ctx, config.CDP, policy, user.Text, password.Text)
	if err != nil {
		return failure(browser.Message(err)), nil
	}
	return jsonResult(p.Object{{Name: "status", Value: state}, {Name: "auth_state_class", Value: state}}), nil
}

func username(ctx context.Context, config Config, passwordKey credentials.Key) (credentials.Value, error) {
	if text := credentials.Strip(config.Env("AIOS_CRED_" + strings.ToUpper(passwordKey.Site) + "_USERNAME")); text != "" {
		return credentials.Value{Text: text, Present: true}, nil
	}
	passwordKey.Kind = credentials.Username
	return config.Credentials.Read(ctx, passwordKey)
}
