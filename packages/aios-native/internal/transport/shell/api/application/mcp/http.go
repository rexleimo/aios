package mcp

import (
	"context"
	"net/http"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

type Handler struct {
	Capability capability.Port
	Root       string
	Previews   *Previews
}

func (h Handler) list(ctx context.Context) map[string]any {
	result := capability.JSON(ctx, h.Capability, []string{"mcp", "list", "--json"})
	data, _ := result["data"].(map[string]any)
	schema, _ := data["schema"].(string)
	if schema != "mcp.list.v1" {
		result["ok"] = false
	}
	return result
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		listed := h.list(r.Context())
		if !boolField(listed, "ok") {
			wire.JSON(w, 502, map[string]any{"ok": false, "error": "mcp-list-failed"}, true)
			return
		}
		data, _ := listed["data"].(map[string]any)
		rows, summary := inventory(data, h.Root)
		drift := data["drift"]
		if drift == nil {
			drift = []any{}
		}
		wire.JSON(w, 200, map[string]any{"ok": true, "rows": rows, "summary": summary, "drift": drift}, true)
		return
	}
	body, err := wire.ReadObject(r, 0)
	if err != nil {
		wire.JSON(w, 400, map[string]any{"ok": false, "error": "invalid-body"}, true)
		return
	}
	if h.Previews == nil {
		wire.JSON(w, 503, map[string]any{"ok": false, "error": "preview-store-unavailable"}, true)
		return
	}
	if r.Method == "DELETE" {
		if id, ok := body["previewId"].(string); ok {
			h.Previews.revoke(id)
			wire.JSON(w, 200, map[string]any{"ok": true}, true)
		} else {
			wire.JSON(w, 400, map[string]any{"ok": false, "error": "invalid-preview-id"}, true)
		}
		return
	}
	status, payload := h.post(r.Context(), body)
	wire.JSON(w, status, payload, true)
}

func (h Handler) post(ctx context.Context, body map[string]any) (int, map[string]any) {
	reply := func(status int, message string) (int, map[string]any) {
		return status, map[string]any{"ok": false, "error": message}
	}
	action, _ := body["action"].(string)
	dryRun := boolField(body, "dryRun")
	writing := writes(action) && !dryRun
	previewID, _ := body["previewId"].(string)
	approval := h.Previews.consume(previewID)
	if writing && !boolField(body, "confirm") {
		return reply(409, "confirmation-required")
	}
	if action == "add" && writing && approval == nil {
		status, result := reply(409, "preview-required")
		result["detail"] = "Run a fresh safe preview, then explicitly approve it."
		return status, result
	}
	listed := h.list(ctx)
	if !boolField(listed, "ok") {
		return reply(502, "mcp-list-failed")
	}
	data, _ := listed["data"].(map[string]any)
	args, err := build(action, body, arrayOrEmpty(data["landings"]))
	if err != nil {
		return reply(400, "invalid-action-arguments")
	}
	bypass := boolField(body, "adopt") || boolField(body, "restore") || boolField(body, "force")
	scope := []string{h.Root, h.Capability.Identity}
	if action == "add" && writing {
		if bypass {
			return reply(409, "unsafe-install-request")
		}
		if approval.Digest != previewDigest(args, scope) {
			return reply(409, "preview-required")
		}
	}
	revision := ""
	if approval != nil {
		revision = approval.Revision
	}
	execution := h.Capability.Execute(ctx, capability.Request{Args: args, Env: map[string]string{"AIOS_MCP_EXPECTED_REVISION": revision}, Timeout: 60 * time.Second, MaxBytes: 8 << 20})
	parsed := capability.Parse(execution.Stdout)
	result, _ := parsed.(map[string]any)
	exitCode, exitOK := result["exitCode"].(float64)
	schema, _ := result["schema"].(string)
	command, _ := result["command"].(string)
	status, _ := result["status"].(string)
	valid := execution.Err == nil && execution.ExitCode == 0 && exitOK && exitCode == 0 && schema == "mcp.action.v1" && command == action && (action == "doctor" || in(status, "installed", "restored", "uninstalled", "adopted", "unchanged", "planned"))
	ok := valid && (action != "add" || dryRun && !bypass && safePreview(result) || !dryRun && in(status, "installed", "unchanged") && !boolField(result, "dryRun"))
	viewArgs := make([]string, 0, len(args))
	for index, arg := range args {
		if index > 0 && args[index-1] == "--entry" {
			arg = "<entry omitted>"
		}
		viewArgs = append(viewArgs, arg)
	}
	payload := map[string]any{
		"ok":              ok,
		"action":          action,
		"exitCode":        execution.ExitCode,
		"argv":            viewArgs,
		"result":          project(result),
		"stderr":          "",
		"refreshRequired": writing,
	}
	if ok && action == "add" && dryRun {
		rev, _ := result["revision"].(string)
		preview, err := h.Previews.issue(previewDigest(args, scope), rev)
		if err != nil {
			return reply(500, "preview-unavailable")
		}
		payload["preview"] = map[string]any{"id": preview["id"], "expiresAt": preview["expiresAt"]}
	}
	if !ok {
		message := "mcp-action-rejected"
		if parsed == nil {
			message = "mcp-execution-failed"
		}
		payload["error"] = message
	}
	return 200, payload
}
