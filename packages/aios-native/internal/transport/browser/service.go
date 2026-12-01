package browser

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

func profileProp() map[string]any { return map[string]any{"type": "string", "default": "default"} }

func toolSchema(name, desc string, props map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		schema["required"] = required
	}
	return map[string]any{"name": name, "description": desc, "inputSchema": schema}
}

// Tools returns the complete browser_* MCP tool schemas matching mcp-server/src/index.ts.
func Tools() []any {
	return []any{
		toolSchema("browser_health", "Report MCP, profile, CDP, and active browser health without launching a browser.", map[string]any{}),
		toolSchema("browser_launch", "Launch browser. Defaults to a visible (headful) browser window unless headless mode is explicitly requested.", map[string]any{
			"profile": profileProp(), "url": map[string]any{"type": "string"},
			"headless": map[string]any{"type": "boolean"}, "visible": map[string]any{"type": "boolean", "default": true},
		}),
		toolSchema("browser_navigate", "Navigate to URL", map[string]any{
			"url": map[string]any{"type": "string"}, "profile": profileProp(),
			"newTab": map[string]any{"type": "boolean", "default": false},
		}),
		toolSchema("browser_click", "Click element", map[string]any{
			"selector": map[string]any{"type": "string"}, "profile": profileProp(),
			"double": map[string]any{"type": "boolean", "default": false},
		}),
		toolSchema("browser_type", "Type text into element", map[string]any{
			"selector": map[string]any{"type": "string"}, "text": map[string]any{"type": "string"}, "profile": profileProp(),
		}),
		toolSchema("browser_set_input_files", "Set files on a file input element", map[string]any{
			"selector": map[string]any{"type": "string"},
			"files":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"profile":  profileProp(),
		}, "selector", "files"),
		toolSchema("browser_snapshot", "Get page snapshot", map[string]any{
			"profile": profileProp(), "mode": map[string]any{"type": "string", "enum": []string{"hybrid", "ax"}, "default": "hybrid"},
			"includeAx": map[string]any{"type": "boolean", "default": false}, "axMaxLines": map[string]any{"type": "number", "default": 350},
			"axVerbose": map[string]any{"type": "boolean", "default": false}, "includeHtml": map[string]any{"type": "boolean", "default": false},
			"htmlMaxChars": map[string]any{"type": "number", "default": 1500},
		}),
		toolSchema("browser_auth_check", "Check whether current page likely requires manual login", map[string]any{"profile": profileProp()}),
		toolSchema("browser_challenge_check", "Check whether current page is blocked by anti-bot challenge (Cloudflare/Google/captcha)", map[string]any{"profile": profileProp()}),
		toolSchema("browser_screenshot", "Take screenshot. By default applies a best-effort DOM PII redaction overlay (emails, phones, credit cards, sensitive selectors) before capture; set redactPii=false to skip.", map[string]any{
			"fullPage": map[string]any{"type": "boolean", "default": false}, "profile": profileProp(),
			"filePath": map[string]any{"type": "string"}, "selector": map[string]any{"type": "string"},
			"redactPii":     map[string]any{"type": "boolean", "default": true},
			"privacyPreset": map[string]any{"type": "string", "enum": []string{"generic", "gmail", "wordpress-admin"}, "default": "generic"},
		}),
		toolSchema("browser_close", "Close browser", map[string]any{"profile": profileProp()}),
		toolSchema("browser_list_tabs", "List all tabs", map[string]any{"profile": profileProp()}),
	}
}

// NewService constructs the Browser MCP service and returns a cleanup callback.
func NewService(cfg Config) (mcp.Service, func(), error) {
	mgr := NewManager(cfg)
	svc := mcp.Service{
		Name: ServerName, Version: ServerVersion, Tools: Tools(),
		Call: func(ctx context.Context, name string, raw json.RawMessage) (any, *mcp.RPCError) {
			res, err := dispatchTool(ctx, mgr, name, raw)
			if err != nil {
				return toolErrorResult(err.Error()), nil
			}
			return toolJSONResult(res), nil
		},
	}
	return svc, func() { mgr.CloseAll(context.Background()) }, nil
}

func toolJSONResult(payload any) map[string]any {
	data, err := json.Marshal(payload)
	if err != nil {
		return toolErrorResult(err.Error())
	}
	return map[string]any{"content": []map[string]string{{"type": "text", "text": string(data)}}}
}

func toolErrorResult(message string) map[string]any {
	data, _ := json.Marshal(map[string]string{"error": message})
	return map[string]any{"content": []map[string]string{{"type": "text", "text": string(data)}}, "isError": true}
}

func decodeArgs(raw json.RawMessage, dst any) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func defaultProfile(profile string) string {
	if trimmed := strings.TrimSpace(profile); trimmed != "" {
		return trimmed
	}
	return DefaultProfileName
}

func requireSession(mgr *Manager, profile string) (string, *Session, error) {
	prof := defaultProfile(profile)
	sess := mgr.GetSession(prof)
	if sess == nil {
		return prof, nil, errors.New("No active page")
	}
	return prof, sess, nil
}

func dispatchTool(ctx context.Context, mgr *Manager, name string, raw json.RawMessage) (any, error) {
	switch name {
	case "browser_health":
		return Health(mgr), nil

	case "browser_launch":
		var args struct {
			Profile  string `json:"profile"`
			URL      string `json:"url"`
			Headless *bool  `json:"headless"`
			Visible  *bool  `json:"visible"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		prof := defaultProfile(args.Profile)
		sess, err := mgr.Launch(ctx, LaunchOptions{Profile: prof, URL: args.URL, Headless: args.Headless, Visible: args.Visible})
		if err != nil {
			return nil, err
		}
		sess.mu.Lock()
		res := LaunchResult{
			Success: true, Profile: prof, EffectiveProfile: sess.effectiveProfile,
			Headless: sess.headless, Visible: sess.visible, LaunchMode: sess.launchMode, ConnectedOverCDP: sess.connectedOverCDP,
		}
		sess.mu.Unlock()
		return res, nil

	case "browser_navigate":
		var args struct {
			URL     string `json:"url"`
			Profile string `json:"profile"`
			NewTab  bool   `json:"newTab"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		if strings.TrimSpace(args.URL) == "" {
			return nil, errors.New("browser_navigate requires url")
		}
		prof := defaultProfile(args.Profile)
		sess := mgr.GetSession(prof)
		var (
			tab *tabEntry
			err error
		)
		if sess == nil {
			sess, err = mgr.Launch(ctx, LaunchOptions{Profile: prof, URL: args.URL})
			if err != nil {
				return nil, err
			}
			tab, _ = sess.RequireActiveTab()
		} else {
			tab, err = sess.Navigate(ctx, args.URL, args.NewTab)
			if err != nil {
				return nil, err
			}
		}
		res := map[string]any{"success": true, "url": args.URL, "profile": prof, "pacingDelayMs": 0}
		if tab != nil {
			probe := probePageSignals(ctx, sess, tab)
			auth, challenge := evaluateAuth(probe), evaluateChallenge(probe)
			res["url"], res["title"], res["pageId"] = probe.URL, probe.Title, tab.id
			res["auth"], res["challenge"] = auth, challenge
			res["requiresHumanAction"] = auth.RequiresHumanLogin || challenge.RequiresHumanVerification
		}
		return res, nil

	case "browser_click":
		var args struct {
			Selector string `json:"selector"`
			Profile  string `json:"profile"`
			Double   bool   `json:"double"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		prof, sess, err := requireSession(mgr, args.Profile)
		if err != nil {
			return nil, err
		}
		return Click(ctx, sess, prof, args.Selector, args.Double)

	case "browser_type":
		var args struct {
			Selector string  `json:"selector"`
			Text     *string `json:"text"`
			Profile  string  `json:"profile"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		if args.Text == nil {
			return nil, errors.New("browser_type requires text")
		}
		prof, sess, err := requireSession(mgr, args.Profile)
		if err != nil {
			return nil, err
		}
		return Type(ctx, sess, prof, args.Selector, *args.Text)

	case "browser_set_input_files":
		var args struct {
			Selector string   `json:"selector"`
			Files    []string `json:"files"`
			Profile  string   `json:"profile"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		prof, sess, err := requireSession(mgr, args.Profile)
		if err != nil {
			return nil, err
		}
		return SetInputFiles(ctx, sess, prof, args.Selector, args.Files)

	case "browser_snapshot":
		var args struct {
			Profile      string `json:"profile"`
			Mode         string `json:"mode"`
			IncludeAx    bool   `json:"includeAx"`
			AxMaxLines   int    `json:"axMaxLines"`
			AxVerbose    bool   `json:"axVerbose"`
			IncludeHTML  bool   `json:"includeHtml"`
			HTMLMaxChars int    `json:"htmlMaxChars"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		prof, sess, err := requireSession(mgr, args.Profile)
		if err != nil {
			return nil, err
		}
		return Snapshot(ctx, sess, prof, SnapshotOptions{
			Mode: args.Mode, IncludeAx: args.IncludeAx, AxMaxLines: args.AxMaxLines,
			AxVerbose: args.AxVerbose, IncludeHTML: args.IncludeHTML, HTMLMaxChars: args.HTMLMaxChars,
		})

	case "browser_auth_check":
		var args struct {
			Profile string `json:"profile"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		prof, sess, err := requireSession(mgr, args.Profile)
		if err != nil {
			return nil, err
		}
		return AuthCheck(ctx, sess, prof)

	case "browser_challenge_check":
		var args struct {
			Profile string `json:"profile"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		prof, sess, err := requireSession(mgr, args.Profile)
		if err != nil {
			return nil, err
		}
		return ChallengeCheck(ctx, sess, prof)

	case "browser_screenshot":
		var args struct {
			FullPage      bool   `json:"fullPage"`
			Profile       string `json:"profile"`
			FilePath      string `json:"filePath"`
			Selector      string `json:"selector"`
			RedactPII     *bool  `json:"redactPii"`
			PrivacyPreset string `json:"privacyPreset"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		prof, sess, err := requireSession(mgr, args.Profile)
		if err != nil {
			return nil, err
		}
		return Screenshot(ctx, sess, ScreenshotOptions{
			FullPage: args.FullPage, Profile: prof, FilePath: args.FilePath,
			Selector: args.Selector, RedactPII: args.RedactPII, PrivacyPreset: args.PrivacyPreset,
		})

	case "browser_close":
		var args struct {
			Profile string `json:"profile"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		prof := defaultProfile(args.Profile)
		if err := mgr.Close(ctx, prof); err != nil {
			return nil, err
		}
		return map[string]any{"success": true, "profile": prof}, nil

	case "browser_list_tabs":
		var args struct {
			Profile string `json:"profile"`
		}
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		prof := defaultProfile(args.Profile)
		sess := mgr.GetSession(prof)
		if sess == nil {
			return map[string]any{"tabs": []TabInfo{}, "profile": prof}, nil
		}
		return map[string]any{"tabs": sess.ListTabs(ctx), "profile": prof}, nil

	default:
		return nil, errors.New("Unknown tool: " + name)
	}
}
