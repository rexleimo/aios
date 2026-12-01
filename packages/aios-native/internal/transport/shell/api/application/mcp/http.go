package mcp

import (
	"context"
	"net/http"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

type Handler struct {
	Capability capability.Port
	Root       string
	Previews   *Previews
}

func (h Handler) list(ctx context.Context) j.Value {
	result := capability.JSON(ctx, h.Capability, []string{"mcp", "list", "--json"})
	if result.Get("data").Get("schema").Text != "mcp.list.v1" {
		result.Set("ok", j.Bool(false))
	}
	return result
}
func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		listed := h.list(r.Context())
		if !listed.Get("ok").Bool {
			wire.JSON(w, 502, map[string]any{"ok": false, "error": "mcp-list-failed"}, true)
			return
		}
		rows, summary := inventory(listed.Get("data"), h.Root)
		drift := listed.Get("data").Get("drift")
		if drift.Nullish() {
			drift = j.Arr()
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
		if id := body.Get("previewId"); id.Kind == j.String {
			h.Previews.revoke(id.Text)
			wire.JSON(w, 200, map[string]any{"ok": true}, true)
		} else {
			wire.JSON(w, 400, map[string]any{"ok": false, "error": "invalid-preview-id"}, true)
		}
		return
	}
	status, payload := h.post(r.Context(), body)
	wire.JSON(w, status, payload, true)
}
func (h Handler) post(ctx context.Context, body j.Value) (int, j.Value) {
	reply := func(status int, message string) (int, j.Value) {
		return status, j.Obj(j.Field("ok", j.Bool(false)), j.Field("error", j.Str(message)))
	}
	action := body.Get("action").Text
	writing := writes(action) && !body.Get("dryRun").Bool
	approval := h.Previews.consume(body.Get("previewId").Text)
	if writing && !body.Get("confirm").Bool {
		return reply(409, "confirmation-required")
	}
	if action == "add" && writing && approval == nil {
		status, result := reply(409, "preview-required")
		result.Set("detail", j.Str("Run a fresh safe preview, then explicitly approve it."))
		return status, result
	}
	listed := h.list(ctx)
	if !listed.Get("ok").Bool {
		return reply(502, "mcp-list-failed")
	}
	args, err := build(action, body, listed.Get("data").Get("landings"))
	if err != nil {
		return reply(400, "invalid-action-arguments")
	}
	bypass := body.Get("adopt").Bool || body.Get("restore").Bool || body.Get("force").Bool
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
	result := capability.Parse(execution.Stdout)
	valid := execution.Err == nil && execution.ExitCode == 0 && result.Get("exitCode").Kind == j.Number && result.Get("exitCode").Num == 0 && result.Get("schema").Text == "mcp.action.v1" && result.Get("command").Text == action && (action == "doctor" || in(result.Get("status").Text, "installed", "restored", "uninstalled", "adopted", "unchanged", "planned"))
	ok := valid && (action != "add" || body.Get("dryRun").Bool && !bypass && safePreview(result) || !body.Get("dryRun").Bool && in(result.Get("status").Text, "installed", "unchanged") && !result.Get("dryRun").Bool)
	viewArgs := []j.Value{}
	for index, arg := range args {
		if index > 0 && args[index-1] == "--entry" {
			arg = "<entry omitted>"
		}
		viewArgs = append(viewArgs, j.Str(arg))
	}
	payload := j.Obj(j.Field("ok", j.Bool(ok)), j.Field("action", j.Str(action)), j.Field("exitCode", j.Num(float64(execution.ExitCode))), j.Field("argv", j.Arr(viewArgs...)), j.Field("result", project(result)), j.Field("stderr", j.Str("")), j.Field("refreshRequired", j.Bool(writing)))
	if ok && action == "add" && body.Get("dryRun").Bool {
		preview, err := h.Previews.issue(previewDigest(args, scope), result.Get("revision").Text)
		if err != nil {
			return reply(500, "preview-unavailable")
		}
		payload.Set("preview", j.Obj(j.Field("id", j.Str(preview["id"].(string))), j.Field("expiresAt", j.Num(float64(preview["expiresAt"].(int64))))))
	}
	if !ok {
		message := "mcp-action-rejected"
		if result.Kind == j.Undefined {
			message = "mcp-execution-failed"
		}
		payload.Set("error", j.Str(message))
	}
	return 200, payload
}
